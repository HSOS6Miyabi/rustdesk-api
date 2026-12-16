import Websock from "./websock";
import WebRTCTransport from "./webrtc_transport";
import {ExtendedRendezvous,encodeWebRTCEndpoint,decodeWebRTCEndpoint,
  fingerprintFromSDP,fingerprintMatches,IceCandidate} from "./webrtc_protocol";
import * as message from "./message.js";
import * as rendezvous from "./rendezvous.js";
import { loadVp9 } from "./codec";
import * as sha256 from "fast-sha256";
import * as globals from "./globals";
import { decompress, mapKey, sleep } from "./common";
import {decodeVp9Frames} from "./video_pacing.mjs";
import {discoverNativeVideoCodecs,NativeVideoDecoder} from "./native_video.mjs";

const PORT = 21116;
// A relay UUID is already waiting. Give direct ICE a short head start
// without reducing the negotiation window for peers that offered no relay.
const RELAY_PREFERENCE_MS = 2500;
// only the first is used to init `HOST`
const HOSTS = [
  "rs-sg.rustdesk.com",
  "rs-cn.rustdesk.com",
  "rs-us.rustdesk.com",
];
let HOST = localStorage.getItem("rendezvous-server") || HOSTS[0];
//根据协议设置为ws或wss
const SCHEMA=location.protocol=="https:"?"wss://":"ws://";

function frameSettings():DOMStringMap|undefined {
  try { return typeof window!=="undefined" ? (window.frameElement as HTMLElement|null)?.dataset : undefined; }
  catch { return undefined; }
}
function connectionHost():string {
  return frameSettings()?.rustdeskHost ?? (localStorage.getItem("custom-rendezvous-server") || HOST);
}
function connectionKey():string {
  return frameSettings()?.rustdeskKey ?? (localStorage.getItem("key") || "");
}
function preferWebRTC():boolean {
  return (frameSettings()?.rustdeskWebrtc ?? sessionStorage.getItem("rustdesk.webclient.webrtc")) === "Y";
}

type MsgboxCallback = (type: string, title: string, text: string) => void;
type DrawCallback = (data: Uint8Array) => void;
//const cursorCanvas = document.createElement("canvas");

export default class Connection {
  _ws: Websock | WebRTCTransport | undefined;
  // Closing a session invalidates work already queued by browsers, including
  // a reconnect on the same Connection instance. Keep setup handles separate
  // from the data transport until the new route is usable.
  private _generation = 0;
  private _opening?: Websock;
  private _pendingRtc?: WebRTCTransport;
  private _cancelDecoderLoad?: () => void;
  _id: string;
  _hash: message.Hash | undefined;
  _msgbox: MsgboxCallback;
  _draw: DrawCallback;
  _peerInfo: message.PeerInfo | undefined;
  _firstFrame: Boolean | undefined;
  _videoDecoder: any;
  _nativeDecoder: any;
  _nativeConfigs: Record<string,any> = {};
  _supportedCodecs: Record<string,boolean|number> = {vp9:true};
  _failedNativeCodecs: Set<string> = new Set();
  _softwareDecoderLoading: Promise<void> | undefined;
  _decoderGeneration: number = 0;
  _nativePixels: Uint8Array | undefined;
  _password: Uint8Array | undefined;
  _options: any;
  _videoTestSpeed: number[];
  _performanceStats: {start:number;frames:number;decode:number;paint:number;bytes:number;
    received:number;decoded:number;dropped:number};
  _fileBridge: any;
  _clipboardPermitted: boolean = true;
  _fileClipboardPermitted: boolean = true;
  _fileClipboard: any;
  _browserClipboardEnabled: boolean = true;
  _sessionMode: string;
  _terminalAdmin: boolean;
  _osUsername: string;
  _osPassword: string;
  //_cursors: { [name: number]: any };

  constructor() {
    this._msgbox = globals.msgbox;
    this._draw = globals.draw;
    this._id = "";
    this._videoTestSpeed = [0, 0];
    this._performanceStats = {start:Date.now(),frames:0,decode:0,paint:0,bytes:0,
      received:0,decoded:0,dropped:0};
    this._sessionMode = "desktop";
    this._terminalAdmin = false;
    this._osUsername = "";
    this._osPassword = "";
    //this._cursors = {};
  }

  setSessionMode(mode: string, administrator: boolean = false) {
    if (!["desktop", "file", "camera", "terminal"].includes(mode)) throw new Error("Unknown session mode");
    this._sessionMode = mode;
    this._terminalAdmin = administrator;
  }

  sendTerminalAction(action: any) {
    if (this._sessionMode !== "terminal") throw new Error("Terminal session required");
    this._ws?.sendMessage({__terminal_action:action} as any);
  }

  setFileBridge(bridge: any) {
    this._fileBridge = bridge;
  }

  sendFileMessage(payload: any) {
    if (this._sessionMode !== "file" || !this._ws) {
      throw new Error("File-transfer session is not connected");
    }
    this._ws.sendMessage(payload);
  }

  setFileClipboard(bridge: any) {
    this._fileClipboard=bridge;
  }

  sendCliprdr(data: any): boolean {
    if(!this._ws||!["desktop","camera"].includes(this._sessionMode)||
       !this._browserClipboardEnabled||this._clipboardPermitted===false||
       this._fileClipboardPermitted===false)return false;
    this._ws.sendMessage({cliprdr:data} as any);
    return true;
  }

  sendClipboardText(text: string): boolean {
    if(!["desktop","camera"].includes(this._sessionMode)||
       !this._ws||!this._browserClipboardEnabled||this._clipboardPermitted===false||
       this._options?.["disable-clipboard"]) return false;
    const content=new TextEncoder().encode(text);
    if(!content.length||content.length>1024*1024)return false;
    this._ws.sendMessage({
      clipboard:message.Clipboard.fromPartial({compress:false,content})
    });
    return true;
  }

  setBrowserClipboardEnabled(enabled: boolean): void {
    this._browserClipboardEnabled=enabled;
    if(!["desktop","camera"].includes(this._sessionMode)||!this._ws||!this._peerInfo)return;
    const yes=message.OptionMessage_BoolOption.Yes;
    const no=message.OptionMessage_BoolOption.No;
    const option=message.OptionMessage.fromPartial({
      disable_clipboard: enabled?no:yes,
      enable_file_transfer: enabled&&this._sessionMode==="desktop"?yes:no
    });
    this._ws.sendMessage({misc:message.Misc.fromPartial({option})});
    if(enabled&&this._fileClipboardPermitted&&this._clipboardPermitted){
      this._fileClipboard?.enable();
      this._fileClipboard?.onConnected();
    }
  }

  fileTransportBuffer() {
    const transport=this._ws as any;
    return Number(transport?._websocket?.bufferedAmount || transport?.channel?.bufferedAmount || 0);
  }

  readRemoteDir(path: string, includeHidden: boolean) {
    if (this._sessionMode !== "file") throw new Error("File-transfer session required");
    this._ws?.sendMessage({file_action:{read_dir:{path,include_hidden:includeHidden}}});
  }

  cancelFileJob(id: number) {
    if (this._sessionMode !== "file") throw new Error("File-transfer session required");
    this._ws?.sendMessage({file_action:{cancel:{id}}});
  }

  credentialStorageKey(id: string = this._id): string {
    const server = String(frameSettings()?.rustdeskHost ?? (localStorage.getItem("custom-rendezvous-server") || localStorage.getItem("rendezvous-server") || "")).trim().toLowerCase();
    return "rustdesk.webclient.credentials.v1:" + JSON.stringify([server, id]);
  }

  clearRememberedPassword(): void {
    if (this._id) localStorage.removeItem(this.credentialStorageKey());
    this._password = undefined;
    if (this._options?.password !== undefined) {
      delete this._options.password;
      if (this._id) {
        const peers = globals.getPeers();
        peers[this._id] = this._options;
        localStorage.setItem("peers", JSON.stringify(peers));
      }
    }
  }

  async start(id: string) {
    const generation = this._generation;
    try {
      await this._start(id);
    } catch (e: any) {
      if (generation !== this._generation) return;
      this.close();
      this.msgbox(
        "error",
        "Connection Error",
        e?.type == "close" ? "Reset by the peer" : String(e)
      );
    }
  }

  async _start(id: string) {
    const generation = this._generation;
    this._id = id;
    this._peerInfo=undefined;this._hash=undefined;this._firstFrame=false;
    if (!this._options) {
      this._options = globals.getPeers()[id] || {};
    }
    // Keep remembered credentials specific to the selected server and device.
    if (this._options.password !== undefined) {
      delete this._options.password;
      const peers = globals.getPeers();
      peers[id] = this._options;
      localStorage.setItem("peers", JSON.stringify(peers));
    }
    if (!this._password && this.getRemember()) {
      const stored = localStorage.getItem(this.credentialStorageKey(id));
      if (stored) {
        try {
          const bytes = JSON.parse(stored);
          if (!Array.isArray(bytes) || bytes.length !== 32 ||
              !bytes.every((byte: unknown) => Number.isInteger(byte) && byte >= 0 && byte <= 255)) {
            throw Error("Invalid credential");
          }
          this._password = Uint8Array.from(bytes);
        } catch {
          localStorage.removeItem(this.credentialStorageKey(id));
        }
      }
    }
    if(this._sessionMode==="desktop"||this._sessionMode==="camera")await this.loadVideoDecoder();
    if(generation!==this._generation)return;
    if(preferWebRTC() &&
       typeof RTCPeerConnection!=="undefined"){
      let attempt: boolean | rendezvous.RendezvousMessage = false;
      try{
        attempt=await this.connectWebRTC(id);
      }catch(error){
        if(generation!==this._generation)return;
        console.warn("WebRTC direct connection failed, switching to WebSocket relay:",error);
      }
      if(generation!==this._generation)return;
      // Only negotiation failures may request another route. A dropped or
      // closed established session must never start a second connection.
      if(attempt===true){
        globals.pushEvent("connection_ready",{secure:true,direct:true});
        return this.msgLoop();
      }
      if(attempt)return this.handleRendezvousResponse(attempt);
    }
    const uri = getDefaultUri();
    const ws = new Websock(uri, true);
    this._opening = ws;
    let msg: rendezvous.RendezvousMessage;
    try {
      console.log(
        new Date() + ": Conntecting to rendezvoous server: " + uri + ", for " + id
      );
      await ws.open();
      if(generation!==this._generation)return;
      console.log(new Date() + ": Connected to rendezvoous server");
      const conn_type = this._sessionMode==="file"
        ? rendezvous.ConnType.FILE_TRANSFER
        : rendezvous.ConnType.DEFAULT_CONN;
      const nat_type = rendezvous.NatType.SYMMETRIC;
      const punch_hole_request = rendezvous.PunchHoleRequest.fromPartial({
        id,
        licence_key: connectionKey() || undefined,
        conn_type,
        nat_type,
        token: sessionStorage.getItem("rustdesk.console.token") || undefined,
      });
      ws.sendRendezvous({ punch_hole_request });
      msg = (await ws.next(12000)) as rendezvous.RendezvousMessage;
    } finally {
      ws.close();
      if(this._opening===ws)this._opening=undefined;
    }
    if(generation!==this._generation)return;
    return this.handleRendezvousResponse(msg);
  }

  private async handleRendezvousResponse(msg: rendezvous.RendezvousMessage) {
    const phr = msg.punch_hole_response;
    const rr = msg.relay_response;
    if (phr) {
      if (phr?.other_failure) {
        this.msgbox("error", "Error", phr?.other_failure);
        return;
      }
      if (phr.failure != rendezvous.PunchHoleResponse_Failure.UNRECOGNIZED) {
        switch (phr?.failure) {
          case rendezvous.PunchHoleResponse_Failure.ID_NOT_EXIST:
            this.msgbox("error", "Error", "ID does not exist");
            break;
          case rendezvous.PunchHoleResponse_Failure.OFFLINE:
            this.msgbox("error", "Error", "Remote desktop is offline");
            break;
          case rendezvous.PunchHoleResponse_Failure.LICENSE_MISMATCH:
            this.msgbox("error", "Error", "Key mismatch");
            break;
          case rendezvous.PunchHoleResponse_Failure.LICENSE_OVERUSE:
            this.msgbox("error", "Error", "Key overuse");
            break;
        }
      }
    } else if (rr) {
      if (rr.refuse_reason) {
        this.msgbox("error", "Error", rr.refuse_reason);
        return;
      }
      if (!rr.version) {
        this.msgbox("error", "Error", "Remote version is low, not support web");
        return;
      }
      if (!rr.uuid) {
        this.msgbox("error", "Error", "Missing relay connection ID");
        return;
      }
      await this.connectRelay(rr);
    }
  }

  // true: handled directly; false: request a new route. Return the actual
  // response when hbbs already provided a relay plan or a terminal error.
  async connectWebRTC(id:string):Promise<boolean | rendezvous.RendezvousMessage>{
    const key=connectionKey();
    if(!key.trim())return false;
    const generation=this._generation;
    const pc=new RTCPeerConnection({
      iceTransportPolicy:"all",
      iceServers:[
        {urls:"stun:stun.cloudflare.com:3478"},
        {urls:"stun:stun.l.google.com:19302"},
        {urls:"stun:stun.antisip.com:3478"}
      ]
    });
    let channel: RTCDataChannel, transport: WebRTCTransport, ws: Websock;
    try{
      channel=pc.createDataChannel("bootstrap",{ordered:true});
      transport=new WebRTCTransport(pc,channel);
      ws=new Websock(getDefaultUri(),true);
    }catch(error){
      pc.close();
      throw error;
    }
    this._opening=ws;
    this._pendingRtc=transport;
    let connected=false,offerSent=false,ready=false;
    let sessionKey="",peerKey:Uint8Array|undefined;
    const pendingLocal:IceCandidate[]=[];
    const pendingRemote:IceCandidate[]=[];
    const sendCandidate=(candidate:IceCandidate)=>{
      try{
        ws.sendICE(candidate);
        // The controlled device's first UDP signaling packet may arrive
        // after the initial candidate; send it again once.
        setTimeout(()=>{
          if(this._opening===ws && !connected && ws._status==="open"){
            try{ws.sendICE(candidate)}catch{}
          }
        },400);
      }catch(error){console.debug("ICE candidate send:",error);}
    };
    pc.onicecandidate=event=>{
      if(this._opening!==ws||!event.candidate||!sessionKey)return;
      const value:IceCandidate={
        id, socket_addr:new Uint8Array(),
        session_key:sessionKey,
        candidate:JSON.stringify(event.candidate.toJSON())
      };
      if(value.candidate.length>8*1024)return;
      if(!offerSent)pendingLocal.push(value);
      else sendCandidate(value);
    };
    const applyRemote=async(ice:IceCandidate)=>{
      if(ice.session_key!==sessionKey||!ice.candidate||ice.candidate.length>8*1024)return;
      if(!pc.remoteDescription){
        if(pendingRemote.length<64)pendingRemote.push(ice);
        return;
      }
      try{await pc.addIceCandidate(JSON.parse(ice.candidate))}
      catch(error){console.debug("ICE candidate rejected:",error);}
    };
    try{
      await ws.open();
      if(generation!==this._generation)return false;
      const offer=await pc.createOffer();
      if(generation!==this._generation)return false;
      await pc.setLocalDescription(offer);
      if(generation!==this._generation)return false;
      const local=pc.localDescription;
      if(!local?.sdp)throw new Error("WebRTC local SDP missing");
      sessionKey=fingerprintFromSDP(local.sdp);
      if(!sessionKey)throw new Error("WebRTC local DTLS fingerprint missing");
      const request=rendezvous.PunchHoleRequest.fromPartial({
        id,licence_key:key,
        conn_type:this._sessionMode==="file" ? rendezvous.ConnType.FILE_TRANSFER : rendezvous.ConnType.DEFAULT_CONN,
        nat_type:rendezvous.NatType.SYMMETRIC,
        token:sessionStorage.getItem("rustdesk.console.token")||""
      });
      ws.sendWebRTCOffer(request,encodeWebRTCEndpoint(local));
      offerSent=true;
      for(const candidate of pendingLocal.splice(0))sendCandidate(candidate);
      let end=Date.now()+15000;
      let fallback: rendezvous.RendezvousMessage | undefined;
      let answerReceived=false;
      while(generation===this._generation && Date.now()<end && !connected){
        if(answerReceived&&channel.readyState==="open"){connected=true;break}
        let message:ExtendedRendezvous;
        try{message=await ws.next(Math.max(1,Math.min(500,end-Date.now()))) as ExtendedRendezvous}
        catch(error){
          if(/timed out|timeout/i.test(String(error)))continue;
          if(fallback)return fallback;
          throw error;
        }
        if(generation!==this._generation)return false;
        if(message.ice_candidate){await applyRemote(message.ice_candidate)}
        if(generation!==this._generation)return false;
        const phr=message.punch_hole_response, rr=message.relay_response;
        if(phr?.other_failure || rr?.refuse_reason)return message;
        const response=rr ?? phr;
        if(!response || answerReceived)continue;
        if(!response.webrtc_sdp_answer){
          // A relay-only peer will not send another answer. A successful
          // TCP-only punch, unlike a rejection, needs a fresh relay request.
          if(rr || !phr?.socket_addr.length)return message;
          return false;
        }
        if(!response.pk?.length)return false;
        try{
          const answer=decodeWebRTCEndpoint(response.webrtc_sdp_answer);
          await pc.setRemoteDescription(answer);
        }catch(error){
          // This browser may not support the offered SDP. The peer may
          // already be waiting at the relay included in this same reply.
          if(rr?.uuid && rr.version)return message;
          throw error;
        }
        if(generation!==this._generation)return false;
        answerReceived=true;
        peerKey=response.pk;
        if(rr?.uuid && rr.version){
          fallback=message;
          end=Math.min(end,Date.now()+RELAY_PREFERENCE_MS);
        }
        for(const candidate of pendingRemote.splice(0)){
          if(generation!==this._generation)return false;
          await applyRemote(candidate);
        }
      }
      if(generation!==this._generation)return false;
      if(!answerReceived||channel.readyState!=="open"||!peerKey?.length)return fallback ?? false;
      this._ws=transport;
      this._pendingRtc=undefined;
      if(!(await this.secure(peerKey)))throw new Error("WebRTC peer identity validation failed");
      ready=generation===this._generation;
      return ready;
    }finally{
      ws.close();
      pc.onicecandidate=null;
      if(this._opening===ws)this._opening=undefined;
      if(this._pendingRtc===transport)this._pendingRtc=undefined;
      if(!ready){
        transport.close();
        if(this._ws===transport)this._ws=undefined;
      }
    }
  }

  async connectRelay(rr: rendezvous.RelayResponse) {
    const pk = rr.pk;
    let uri = rr.relay_server;
    if (uri) {
      uri = getrUriFromRs(uri, true, 2);
    } else {
      uri = getDefaultUri(true);
    }
    const uuid = rr.uuid;
    console.log(new Date() + ": Connecting to relay server: " + uri);
    const ws = new Websock(uri, false);
    this._opening = ws;
    await ws.open();
    if(this._opening!==ws)return;
    this._opening = undefined;
    console.log(new Date() + ": Connected to relay server");
    this._ws = ws;
    const request_relay = rendezvous.RequestRelay.fromPartial({
      licence_key: connectionKey() || undefined,
      uuid,
    });
    ws.sendRendezvous({ request_relay });
    const secure = (await this.secure(pk)) || false;
    if(this._ws!==ws)return;
    globals.pushEvent("connection_ready", { secure, direct: false });
    await this.msgLoop();
  }

  async secure(pk: Uint8Array | undefined) {
    const ws=this._ws;
    if(!ws)return;
    const isRTC=ws instanceof WebRTCTransport;
    if (pk) {
      const RS_PK = "OeVuKk5nlHiXp+APNn0Y3pC1Iwpwn44JGqrQCsWqmBw=";
      try {
        pk = await globals.verify(pk, connectionKey() || RS_PK);
        if (pk) {
          const idpk = message.IdPk.decode(pk);
          if (idpk.id == this._id) {
            pk = idpk.pk;
          }
        }
        if (pk?.length != 32) {
          pk = undefined;
        }
      } catch (e) {
        console.error(e);
        pk = undefined;
      }
      if(this._ws!==ws)return;
      if (!pk)
        console.error(
          "Handshake failed: invalid public key from rendezvous server"
        );
    }
    if(isRTC&&!pk)throw new Error("WebRTC server identity could not be verified");
    if (!pk) {
      // send an empty message out in case server is setting up secure and waiting for first message
      const public_key = message.PublicKey.fromPartial({});
      ws.sendMessage({ public_key });
      return;
    }
    const msg = (await ws.next(12000)) as message.Message;
    if(this._ws!==ws)return;
    let signedId: any = msg?.signed_id;
    if(isRTC&&!signedId)throw new Error("WebRTC peer did not provide a signed identity");
    if (!signedId) {
      console.error("Handshake failed: invalid message type");
      const public_key = message.PublicKey.fromPartial({});
      ws.sendMessage({ public_key });
      return;
    }
    try {
      signedId = await globals.verify(signedId.id, Uint8Array.from(pk!));
    } catch (e) {
      console.error(e);
      if(this._ws!==ws)return;
      // fall back to non-secure connection in case pk mismatch
      console.error("pk mismatch, fall back to non-secure");
      const public_key = message.PublicKey.fromPartial({});
      ws.sendMessage({ public_key });
      return;
    }
    if(this._ws!==ws)return;
    if(isRTC&&!fingerprintMatches(signedId,(ws as WebRTCTransport).remoteSDP())){
      throw new Error("WebRTC DTLS certificate does not match the signed peer identity");
    }
    const idpk = message.IdPk.decode(signedId);
    const id = idpk.id;
    const theirPk = idpk.pk;
    if(isRTC&&id!==this._id)throw new Error("WebRTC peer ID mismatch");
    if (id != this._id!) {
      console.error("Handshake failed: sign failure");
      const public_key = message.PublicKey.fromPartial({});
      ws.sendMessage({ public_key });
      return;
    }
    if(isRTC&&theirPk.length!==32)throw new Error("Invalid WebRTC peer public key");
    if (theirPk.length != 32) {
      console.error(
        "Handshake failed: invalid public box key length from peer"
      );
      const public_key = message.PublicKey.fromPartial({});
      ws.sendMessage({ public_key });
      return;
    }
    const [mySk, asymmetric_value] = globals.genBoxKeyPair();
    const secret_key = globals.genSecretKey();
    const symmetric_value = globals.seal(secret_key, theirPk, mySk);
    const public_key = message.PublicKey.fromPartial({
      asymmetric_value,
      symmetric_value,
    });
    ws.sendMessage({ public_key });
    ws.setSecretKey(secret_key);
    console.log("secured");
    return true;
  }

  async msgLoop() {
    const ws=this._ws;
    while (ws && ws===this._ws) {
      const msg = (await ws.next()) as message.Message;
      if(ws!==this._ws)return;
      // console.log("msg", msg);
      if (msg?.hash) {
        this._hash = msg?.hash;
        const tmp = this.getOption('tmppwd')
        if(!this._password && tmp){
          this._password = Uint8Array.from(JSON.parse("[" + tmp + "]"));
          this.setOption('tmppwd', '')
        }
        if(this._sessionMode==="terminal"&&this._terminalAdmin){
          this.msgbox("terminal-admin-login-password","","");
          continue;
        }
        if (!this._password)
          this.msgbox("input-password", "Password Required", "");
        this.login();
      } else if (msg?.test_delay) {
        const test_delay = msg?.test_delay;
        console.log(test_delay);
        if (!test_delay.from_client) {
          this._ws?.sendMessage({ test_delay });
        }
      } else if (msg?.login_response) {
        const r = msg?.login_response;
        if (r.error) {
          if (r.error == "Wrong Password") {
            this.clearRememberedPassword();
            this.msgbox(
              "re-input-password",
              r.error,
              "Do you want to enter again?"
            );
          } else {
            this.msgbox("error", "Login Error", r.error);
          }
        } else if (r.peer_info) {
          this.handlePeerInfo(r.peer_info);
        }
      } else if ((msg as any)?.peer_info) {
        const info=(msg as any).peer_info as message.PeerInfo;
        if(this._peerInfo){
          this._peerInfo.displays=info.displays;
          globals.pushEvent('sync_peer_info',{displays:info.displays});
        }
      } else if (msg?.video_frame) {
        if(this._peerInfo)this.handleVideoFrame(msg.video_frame);
        else this.sendVideoReceived();
      } else if (msg?.cliprdr) {
        if(["desktop","camera"].includes(this._sessionMode))
          await this._fileClipboard?.handle(msg.cliprdr);
      } else if (msg?.clipboard) {
        const cb = msg?.clipboard;
        if (cb.compress) {
          const c = await decompress(cb.content);
          if(ws!==this._ws)return;
          if (!c) continue;
          cb.content = c;
        }
        if(["desktop","camera"].includes(this._sessionMode)){
          globals.receiveRemoteClipboard(new TextDecoder().decode(cb.content));
        }
      } else if (msg?.cursor_data) {
        const cd = msg?.cursor_data;
        const c = await decompress(cd.colors);
        if(ws!==this._ws)return;
        if (!c) continue;
        cd.colors = c;
        globals.pushEvent("cursor_data", cd);
        /*
        let ctx = cursorCanvas.getContext("2d");
        cursorCanvas.width = cd.width;
        cursorCanvas.height = cd.height;
        let imgData = new ImageData(
          new Uint8ClampedArray(c),
          cd.width,
          cd.height
        );
        ctx?.clearRect(0, 0, cd.width, cd.height);
        ctx?.putImageData(imgData, 0, 0);
        let url = cursorCanvas.toDataURL();
        const img = document.createElement("img");
        img.src = url;
        this._cursors[cd.id] = img;
        //cursorCanvas.width /= 2.;
        //cursorCanvas.height /= 2.;
        //ctx?.drawImage(img, cursorCanvas.width, cursorCanvas.height);
        url = cursorCanvas.toDataURL();
        document.body.style.cursor =
          "url(" + url + ")" + cd.hotx + " " + cd.hoty + ", default";
        console.log(document.body.style.cursor);
        */
      } else if (msg?.cursor_id) {
        globals.pushEvent("cursor_id", { id: msg?.cursor_id });
      } else if (msg?.cursor_position) {
        globals.pushEvent("cursor_position", msg?.cursor_position);
      } else if (msg?.misc) {
        if (this.handleMisc(msg.misc) === false) break;
      } else if(msg?.file_action?.send_confirm) {
        this._fileBridge?.confirm(msg.file_action.send_confirm);
      } else if((msg as any)?.terminal_response){
        const response=(msg as any).terminal_response;
        if(response.type==="data"&&response.data instanceof Uint8Array){
          let bytes=response.data;
          if(response.compressed){
            const uncompressed=await decompress(bytes);
            if(ws!==this._ws)return;
            if(!uncompressed)continue;
            bytes=uncompressed;
          }
          let encoded="";
          for(let i=0;i<bytes.length;i+=8192)encoded+=String.fromCharCode(...bytes.subarray(i,i+8192));
          response.data=btoa(encoded);
        }
        globals.pushEvent("terminal_response",response);
      } else if(msg?.file_response){
        const response=msg.file_response;
        const handled=await this._fileBridge?.handleMessage(msg);
        if(ws!==this._ws)return;
        if(response.dir&&!this._fileBridge?.isRetired?.(response.dir.id))
          globals.pushEvent("file_dir",{value:JSON.stringify(response.dir),is_local:false});
        if(response.error&&!handled)globals.pushEvent("job_error",{id:response.error.id,err:response.error.error});
        if(response.done&&!handled)globals.pushEvent("job_done",{id:response.done.id,file_num:response.done.file_num});
      } else if (msg?.audio_frame) {
        globals.playAudio(msg?.audio_frame.data);
      }
    }
  }

  msgbox(type_: string, title: string, text: string) {
    this._msgbox?.(type_, title, text);
  }

  draw(frame: any) {
    this._draw?.(frame);
  }

  close() {
    this._generation++;
    this._opening?.close();
    this._opening=undefined;
    this._pendingRtc?.close();
    this._pendingRtc=undefined;
    this._fileClipboard?.close();
    this._fileBridge?.close();
    this._ws?.close();
    this._ws=undefined;
    this._peerInfo=undefined;
    this._hash=undefined;
    this.resetDecoder();
  }

  private resetDecoder() {
    this._decoderGeneration++;
    this._cancelDecoderLoad?.();
    this._cancelDecoderLoad=undefined;
    this._softwareDecoderLoading=undefined;
    this._nativeDecoder?.close();
    this._nativeDecoder=undefined;
    this._nativePixels=undefined;
    this._videoDecoder?.close();
    this._videoDecoder=undefined;
  }

  refresh() {
    const misc = message.Misc.fromPartial({ refresh_video: true });
    this._ws?.sendMessage({ misc });
  }

  setMsgbox(callback: MsgboxCallback) {
    this._msgbox = callback;
  }

  setDraw(callback: DrawCallback) {
    this._draw = callback;
  }

  login(password: string | undefined = undefined, osUsername: string = "", osPassword: string = "") {
    if (this._sessionMode==="terminal") {
      this._osUsername=osUsername;
      this._osPassword=osPassword;
    }
    if (password) {
      const salt = this._hash?.salt;
      let p = hash([password, salt!]);
      this._password = p;
      const challenge = this._hash?.challenge;
      p = hash([p, challenge!]);
      this.msgbox("connecting", "Connecting...", "Logging in...");
      this._sendLoginMessage(p);
    } else {
      let p = this._password;
      if (p) {
        const challenge = this._hash?.challenge;
        p = hash([p, challenge!]);
      }
      this._sendLoginMessage(p);
    }
  }

  async reconnect() {
    this.close();
    // Transfer and clipboard bridges are permanently closed with the old
    // connection. Never reuse their pending jobs on the replacement socket.
    if(globals.getConn?.()===this)globals.attachSessionBridges(this);
    await this.start(this._id);
  }

  _sendLoginMessage(password: Uint8Array | undefined = undefined) {
    const login_request = message.LoginRequest.fromPartial({
      username: this._id!,
      my_id: "web", // to-do
      my_name: "web", // to-do
      password,
      option: this.getOptionMessage(),
      video_ack_required: true,
    });
    if(this._sessionMode==="file"){
      login_request.file_transfer=message.FileTransfer.fromPartial({dir:"",show_hidden:false});
    }
    const outgoing:any={login_request,__video_codecs:this._supportedCodecs};
    if(this._sessionMode==="camera"||this._sessionMode==="terminal")outgoing.__login_mode=this._sessionMode;
    if(this._sessionMode==="terminal")outgoing.__os_login={username:this._osUsername,password:this._osPassword};
    this._ws?.sendMessage(outgoing);
  }

  getOptionMessage(): message.OptionMessage | undefined {
    let n = 0;
    const msg = message.OptionMessage.fromPartial({});
    const q = this.getImageQualityEnum(this.getImageQuality(), true);
    const yes = message.OptionMessage_BoolOption.Yes;
    if (q != undefined) {
      msg.image_quality = q;
      n += 1;
    }
    if (this._options["show-remote-cursor"]) {
      msg.show_remote_cursor = yes;
      n += 1;
    }
    if (this._options["lock-after-session-end"]) {
      msg.lock_after_session_end = yes;
      n += 1;
    }
    if (this._options["privacy-mode"]) {
      msg.privacy_mode = yes;
      n += 1;
    }
    if (this._options["disable-audio"]) {
      msg.disable_audio = yes;
      n += 1;
    }
    // RustDesk 1.5.x leaves file clipboard disabled unless the login
    // option explicitly requests it, independently of file-transfer sessions.
    if(this._sessionMode==="desktop"){
      msg.enable_file_transfer=this._browserClipboardEnabled&&!this._options["view-only"]
        ?yes:message.OptionMessage_BoolOption.No;
      n+=1;
    }
    if(["desktop","camera"].includes(this._sessionMode)){
      msg.disable_clipboard=this._browserClipboardEnabled&&
        !this._options["view-only"]&&!this._options["disable-clipboard"]
        ?message.OptionMessage_BoolOption.No:yes;
      n+=1;
    }
    return n > 0 ? msg : undefined;
  }

  sendVideoReceived() {
    const misc = message.Misc.fromPartial({ video_received: true });
    this._ws?.sendMessage({ misc });
  }

  // Decoder time includes waiting in the browser's video queue. Display time
  // includes conversion to RGBA and the Flutter image update.
  reportVideoPerformance(decodeMs:number,paintMs:number,codec:string,backend:string):void {
    const stats=this._performanceStats;
    stats.frames++;
    stats.decode+=decodeMs;
    stats.paint+=paintMs;
    const now=Date.now(),period=now-stats.start;
    if(period<2500)return;
    const rate=(count:number)=>Math.round(count*10000/period)/10;
    globals.reportRemotePerformance({
      fps:rate(stats.frames),
      received_fps:rate(stats.received),
      decoded_fps:rate(stats.decoded),
      display_fps:rate(stats.frames),
      decode_ms:stats.frames?Math.round(stats.decode/stats.frames*10)/10:0,
      render_ms:stats.frames?Math.round(stats.paint/stats.frames*10)/10:0,
      encoded_kbps:Math.round(stats.bytes*8/Math.max(1,period)),
      dropped_frames:stats.dropped,
      decode_queue:this._nativeDecoder?.queueSize||0,
      codec:codec.toUpperCase(),
      decoder:backend,
      buffered_bytes:this.fileTransportBuffer(),
      transport:this._ws instanceof WebRTCTransport?"WebRTC":"WebSocket"
    });
    this._performanceStats={start:now,frames:0,decode:0,paint:0,bytes:0,
      received:0,decoded:0,dropped:0};
  }

  async drawNativeFrame(frame:any,display:number):Promise<boolean>{
    // The official Flutter WebClient imports WebCodecs VideoFrames directly
    // as images. It takes ownership and closes each frame after GPU import.
    // If this API is unavailable, use the compatible RGBA image callback.
    if(typeof (window as any).onVideoFrame==="function"){
      (window as any).onVideoFrame(display,frame);
      this.firstDecodedFrame();
      return true;
    }
    if(typeof window.onRgba!=="function")return false;
    const width=frame.displayWidth,height=frame.displayHeight;
    const count=width*height*4;
    if(!Number.isSafeInteger(count)||count<=0||count>128*1024*1024){
      throw new Error("Invalid browser video frame size");
    }
    if(!this._nativePixels||this._nativePixels.length!==count)
      this._nativePixels=new Uint8Array(count);
    // This path reads decoded pixels only once and avoids WebGL readPixels,
    // the extra vertical flip, and the OGV.js YUV-to-RGB render pass.
    const decoder=this._nativeDecoder,pixels=this._nativePixels;
    await frame.copyTo(pixels,{format:"RGBA",
      layout:[{offset:0,stride:width*4}]});
    if(decoder!==this._nativeDecoder||pixels!==this._nativePixels)return false;
    window.onRgba(display,pixels);
    this.firstDecodedFrame();
    return false;
  }

  private firstDecodedFrame(){
    if(this._firstFrame)return;
    this._firstFrame=true;
    this.msgbox("","","");
  }

  handleVideoFrame(vf: message.VideoFrame) {
    const available=[
      ["h265",vf.h265s?.frames],["h264",vf.h264s?.frames],
      ["av1",vf.av1s?.frames],["vp9",vf.vp9s?.frames],
      ["vp8",vf.vp8s?.frames]
    ] as Array<[string,any[]|undefined]>;
    const video=available.find(([,frames])=>frames?.length);
    if(!video){this.sendVideoReceived();return}
    const [codec,frames]=video;
    const display=Number.isInteger(vf.display)&&vf.display>=0?vf.display:0;
    const stats=this._performanceStats;
    stats.received+=frames!.length;
    stats.bytes+=frames!.reduce((sum,frame)=>sum+(frame.data?.byteLength||0),0);

    const nativeConfig=this._nativeConfigs[codec];
    if(nativeConfig){
      if(!this._nativeDecoder||this._nativeDecoder.codec!==codec){
        this._nativeDecoder?.close();
        this._nativeDecoder=new NativeVideoDecoder({
          codec,config:nativeConfig,
          acknowledge:()=>this.sendVideoReceived(),
          requestKeyFrame:()=>this.refresh(),
          onFailure:(error:any)=>this.fallbackFromNativeDecoder(codec,error),
          onDecoded:()=>{this._performanceStats.decoded++},
          onDropped:()=>{this._performanceStats.dropped++},
          display:async(frame:any,decodeMs:number,_bytes:number,displayIndex:number)=>{
            const decoder=this._nativeDecoder,started=performance.now();
            const transferred=await this.drawNativeFrame(frame,displayIndex);
            if(decoder!==this._nativeDecoder)return transferred;
            this.reportVideoPerformance(decodeMs,performance.now()-started,codec,
              transferred?"WebCodecs · 直接显示":"WebCodecs");
            return transferred;
          }
        });
      }
      this._nativeDecoder.decode(frames,display);
      return;
    }

    if(codec!=="vp9"||!this._videoDecoder){
      this.sendVideoReceived();
      if(codec!=="vp9")this.fallbackFromNativeDecoder(codec,
        new Error("Browser decoder does not support "+codec));
      return;
    }
    const decoder=this._videoDecoder;
    decodeVp9Frames(frames,decoder,
      ()=>{if(decoder===this._videoDecoder)this.sendVideoReceived()},
      (frame:any,decodeMs:number)=>{
        if(decoder!==this._videoDecoder)return;
        const started=performance.now();
        this.draw(frame);
        this.firstDecodedFrame();
        this._performanceStats.decoded+=frames!.length;
        this.reportVideoPerformance(decodeMs,performance.now()-started,codec,"WebAssembly");
      });
  }

  async fallbackFromNativeDecoder(codec:string,error:unknown):Promise<void>{
    if(this._failedNativeCodecs.has(codec))return;
    this._failedNativeCodecs.add(codec);
    console.warn("Browser video decoder unavailable for "+codec+", selecting VP9 fallback",error);
    if(this._nativeDecoder?.codec===codec){
      this._nativeDecoder.close();
      this._nativeDecoder=undefined;
    }
    delete this._nativeConfigs[codec];
    if(codec!=="vp9"){
      this._supportedCodecs[codec]=false;
      try{
        this._ws?.sendMessage({misc:{option:message.OptionMessage.fromPartial({})},
          __video_codecs:this._supportedCodecs} as any);
      }catch(updateError){console.warn("Video capability update failed",updateError)}
    }
    const generation=this._decoderGeneration;
    try{
      await this.ensureSoftwareVp9Decoder();
      if(generation===this._decoderGeneration)this.refresh();
    }catch(loadError){
      if(generation===this._decoderGeneration)this.msgbox("error","Video Decoder",String(loadError));
    }
  }

  handlePeerInfo(pi: message.PeerInfo) {
    if (pi.displays.length == 0 && (this._sessionMode==="desktop"||this._sessionMode==="camera")) {
      this.msgbox("error", "Remote Error", "No Display");
      return;
    }
    this._peerInfo=pi;
    globals.pushEvent("peer_info", {...pi,features:pi.features??{},resolutions:[]});
    if(this._sessionMode==="desktop"||this._sessionMode==="camera")
      this.msgbox("success", "Successful", "Connected, waiting for image...");
    if(["desktop","camera"].includes(this._sessionMode))this._fileClipboard?.onConnected();
    if(this._sessionMode==="file")this.readRemoteDir("",false);
    const p = this.shouldAutoLogin();
    if (p) this.inputOsPassword(p);
    const username = this.getOption("info")?.username;
    if (username && !pi.username) pi.username = username;
    this.setOption("info", pi);
    if (this.getRemember() && this._password?.length === 32) {
      localStorage.setItem(this.credentialStorageKey(), JSON.stringify(Array.from(this._password)));
    } else {
      this.clearRememberedPassword();
    }
  }

  shouldAutoLogin(): string {
    const l = this.getOption("lock-after-session-end");
    const a = !!this.getOption("auto-login");
    const p = this.getOption("os-password");
    if (p && l && a) {
      return p;
    }
    return "";
  }

  handleMisc(misc: message.Misc): boolean {
    if (misc.audio_format) {
      globals.initAudio(
        misc.audio_format.channels,
        misc.audio_format.sample_rate
      );
    } else if (misc.chat_message) {
      globals.pushEvent("chat", { text: misc.chat_message.text });
    } else if (misc.permission_info) {
      const p = misc.permission_info;
      console.info("Change permission " + p.permission + " -> " + p.enabled);
      let name;
      switch (p.permission) {
        case message.PermissionInfo_Permission.Keyboard:
          name = "keyboard";
          break;
        case message.PermissionInfo_Permission.Clipboard:
          this._clipboardPermitted=Boolean(p.enabled);
          if(!p.enabled)this._fileClipboard?.disable();
          else if(this._browserClipboardEnabled&&this._fileClipboardPermitted)
            this._fileClipboard?.enable();
          name = "clipboard";
          break;
        case message.PermissionInfo_Permission.File:
          this._fileClipboardPermitted=Boolean(p.enabled);
          if(!p.enabled)this._fileClipboard?.disable();
          else if(this._browserClipboardEnabled&&this._clipboardPermitted)
            this._fileClipboard?.enable();
          globals.reportRemoteFileClipboardPermission(Boolean(p.enabled));
          name="file";
          break;
        case message.PermissionInfo_Permission.Audio:
          name = "audio";
          break;
        default:
          return true;
      }
      globals.pushEvent("permission", { [name]: p.enabled });
    } else if (misc.switch_display && this._peerInfo) {
      const loading=this.loadVideoDecoder(),generation=this._decoderGeneration;
      loading.catch(error=>{
        if(generation===this._decoderGeneration)this.msgbox("error","Video Decoder",String(error));
      });
      globals.pushEvent("switch_display", misc.switch_display);
    } else if (misc.close_reason) {
      this.msgbox("error", "Connection Error", misc.close_reason);
      this.close();
      return false;
    }
    return true;
  }

  getRemember(): Boolean {
    return this._options["remember"] || false;
  }

  setRemember(v: Boolean) {
    this.setOption("remember", Boolean(v));
    if (!v) this.clearRememberedPassword();
  }

  getOption(name: string): any {
    return this._options[name];
  }

  setOption(name: string, value: any) {
    if (value == undefined) {
      delete this._options[name];
    } else {
      this._options[name] = value;
    }
    this._options["tm"] = new Date().getTime();
    const peers = globals.getPeers();
    peers[this._id] = this._options;
    localStorage.setItem("peers", JSON.stringify(peers));
  }

  inputKey(
    name: string,
    down: boolean,
    press: boolean,
    alt: Boolean,
    ctrl: Boolean,
    shift: Boolean,
    command: Boolean
  ) {
    const key_event = mapKey(name, globals.isDesktop());
    if (!key_event) return;
    if (alt && (name == "VK_MENU" || name == "RAlt")) {
      alt = false;
    }
    if (ctrl && (name == "VK_CONTROL" || name == "RControl")) {
      ctrl = false;
    }
    if (shift && (name == "VK_SHIFT" || name == "RShift")) {
      shift = false;
    }
    if (command && (name == "Meta" || name == "RWin")) {
      command = false;
    }
    key_event.down = down;
    key_event.press = press;
    key_event.modifiers = this.getMod(alt, ctrl, shift, command);
    this._ws?.sendMessage({ key_event });
  }

  ctrlAltDel() {
    const key_event = message.KeyEvent.fromPartial({ down: true });
    if (this._peerInfo?.platform == "Windows") {
      key_event.control_key = message.ControlKey.CtrlAltDel;
    } else {
      key_event.control_key = message.ControlKey.Delete;
      key_event.modifiers = this.getMod(true, true, false, false);
    }
    this._ws?.sendMessage({ key_event });
  }

  inputString(seq: string) {
    const key_event = message.KeyEvent.fromPartial({ seq });
    this._ws?.sendMessage({ key_event });
  }

  switchDisplay(display: number) {
    const switch_display = message.SwitchDisplay.fromPartial({ display });
    const misc = message.Misc.fromPartial({ switch_display });
    this._ws?.sendMessage({ misc });
  }

  async inputOsPassword(seq: string) {
    const ws=this._ws;
    this.inputMouse();
    await sleep(50);
    if(ws!==this._ws)return;
    this.inputMouse(0, 3, 3);
    await sleep(50);
    if(ws!==this._ws)return;
    this.inputMouse(1 | (1 << 3));
    this.inputMouse(2 | (1 << 3));
    await sleep(1200);
    if(ws!==this._ws)return;
    const key_event = message.KeyEvent.fromPartial({ press: true, seq });
    this._ws?.sendMessage({ key_event });
  }

  lockScreen() {
    const key_event = message.KeyEvent.fromPartial({
      down: true,
      control_key: message.ControlKey.LockScreen,
    });
    this._ws?.sendMessage({ key_event });
  }

  getMod(alt: Boolean, ctrl: Boolean, shift: Boolean, command: Boolean) {
    const mod: message.ControlKey[] = [];
    if (alt) mod.push(message.ControlKey.Alt);
    if (ctrl) mod.push(message.ControlKey.Control);
    if (shift) mod.push(message.ControlKey.Shift);
    if (command) mod.push(message.ControlKey.Meta);
    return mod;
  }

  inputMouse(
    mask: number = 0,
    x: number = 0,
    y: number = 0,
    alt: Boolean = false,
    ctrl: Boolean = false,
    shift: Boolean = false,
    command: Boolean = false
  ) {
    const mouse_event = message.MouseEvent.fromPartial({
      mask,
      x,
      y,
      modifiers: this.getMod(alt, ctrl, shift, command),
    });
    this._ws?.sendMessage({ mouse_event });
  }

  toggleOption(name: string) {
    const v = !this._options[name];
    const option = message.OptionMessage.fromPartial({});
    const v2 = v
      ? message.OptionMessage_BoolOption.Yes
      : message.OptionMessage_BoolOption.No;
    switch (name) {
      case "show-remote-cursor":
        option.show_remote_cursor = v2;
        break;
      case "disable-audio":
        option.disable_audio = v2;
        break;
      case "disable-clipboard":
        option.disable_clipboard = v2;
        break;
      case "lock-after-session-end":
        option.lock_after_session_end = v2;
        break;
      case "privacy-mode":
        option.privacy_mode = v2;
        break;
      case "block-input":
        option.block_input = message.OptionMessage_BoolOption.Yes;
        break;
      case "unblock-input":
        option.block_input = message.OptionMessage_BoolOption.No;
        break;
      default:
        return;
    }
    if (name.indexOf("block-input") < 0) this.setOption(name, v);
    const misc = message.Misc.fromPartial({ option });
    this._ws?.sendMessage({ misc });
  }

  getImageQuality() {
    return this.getOption("image-quality");
  }

  getImageQualityEnum(
    value: string,
    ignoreDefault: Boolean
  ): message.ImageQuality | undefined {
    switch (value) {
      case "low":
        return message.ImageQuality.Low;
      case "best":
        return message.ImageQuality.Best;
      case "balanced":
        return ignoreDefault ? undefined : message.ImageQuality.Balanced;
      default:
        return undefined;
    }
  }

  setImageQuality(value: string) {
    this.setOption("image-quality", value);
    const image_quality = this.getImageQualityEnum(value, false);
    if (image_quality == undefined) return;
    const option = message.OptionMessage.fromPartial({ image_quality });
    const misc = message.Misc.fromPartial({ option });
    this._ws?.sendMessage({ misc });
  }

  async loadVideoDecoder():Promise<void> {
    this.resetDecoder();
    const generation=this._decoderGeneration;
    const supported=await discoverNativeVideoCodecs();
    if(generation!==this._decoderGeneration)return;
    this._nativeConfigs=Object.fromEntries(Object.entries(supported)
      .filter(([codec])=>!this._failedNativeCodecs.has(codec)));
    this._supportedCodecs={vp9:true};
    for(const codec of Object.keys(this._nativeConfigs))
      this._supportedCodecs[codec]=true;
    // The remote peer chooses a codec common to both devices. Every format
    // advertised here is backed by a browser decoder; VP9 also has OGV.js.
    if(!this._nativeConfigs.vp9)await this.ensureSoftwareVp9Decoder();
  }

  async ensureSoftwareVp9Decoder():Promise<void> {
    if(this._videoDecoder)return;
    if(this._softwareDecoderLoading)return this._softwareDecoderLoading;
    const generation=this._decoderGeneration;
    const loading=new Promise<void>((resolve,reject)=>{
      let completed=false;
      const timeout=setTimeout(()=>{
        if(completed)return;
        completed=true;
        reject(new Error("VP9 video decoder initialization timed out"));
      },12000);
      this._cancelDecoderLoad=()=>{
        if(completed)return;
        completed=true;
        clearTimeout(timeout);
        resolve();
      };
      const ready=(decoder:any)=>{
        if(completed||generation!==this._decoderGeneration){
          decoder.close?.();
          if(!completed){completed=true;clearTimeout(timeout);reject(new Error("Video session changed"))}
          return;
        }
        completed=true;
        clearTimeout(timeout);
        this._videoDecoder=decoder;
        resolve();
      };
      loadVp9(ready).catch((error:any)=>{
        if(completed)return;
        completed=true;
        clearTimeout(timeout);
        reject(error);
      });
    });
    this._softwareDecoderLoading=loading;
    try{await loading}finally{
      if(this._softwareDecoderLoading===loading){
        this._cancelDecoderLoad=undefined;
        this._softwareDecoderLoading=undefined;
      }
    }
  }

}

function testDelay() {
  var nearest = "";
  HOSTS.forEach((host) => {
    const now = new Date().getTime();
    new Websock(getrUriFromRs(host), true).open().then(() => {
      console.log("latency of " + host + ": " + (new Date().getTime() - now));
      if (!nearest) {
        HOST = host;
        localStorage.setItem("rendezvous-server", host);
      }
    });
  });
}


function getDefaultUri(isRelay: Boolean = false): string {
  return getrUriFromRs(connectionHost(), isRelay);
}
/*
function isHttps() {
  return window.location.protocol === "https:"
}

function domain(uri: string) {
    return uri.indexOf(":") > 0 ? uri.split(":")[0] : uri
}*/

function getrUriFromRs(
  uri: string,
  isRelay: Boolean = false,
  roffset: number = 0
): string {
  const configuredWsHost = String((window as any).ws_host || "").trim().replace(/\\/g, "/").replace(/\/+$/, "");
  if (location.protocol === "https:" && configuredWsHost) {
    if (!configuredWsHost.startsWith("wss://")) {
      throw new Error("The configured WebSocket endpoint must use wss:// on HTTPS pages");
    }
    return configuredWsHost + (isRelay ? "/ws/relay" : "/ws/id");
  }
  // Only a bracketed IPv6 literal has an unambiguous optional port.
  // A relay advertised with its own port uses a different offset from the
  // relay derived from the configured ID server.
  const endpoint = uri.trim();
  const explicit = /^(\[[^\]]+\]|[^:]+):(\d+)$/.exec(endpoint);
  if (explicit) {
    const port = Number(explicit[2]) + (isRelay ? roffset || 3 : 2);
    return SCHEMA + explicit[1] + ":" + port;
  }
  const host = endpoint.includes(":") && !endpoint.startsWith("[")
    ? "[" + endpoint + "]" : endpoint;
  return SCHEMA + host + ":" + (PORT + (isRelay ? 3 : 2));
}

function hash(datas: (string | Uint8Array)[]): Uint8Array {
  const hasher = new sha256.Hash();
  datas.forEach((data) => {
    if (typeof data == "string") {
      data = new TextEncoder().encode(data);
    }
    return hasher.update(data);
  });
  return hasher.digest();
}
