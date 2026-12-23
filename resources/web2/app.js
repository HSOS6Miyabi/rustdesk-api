"use strict";
(() => {
  const el = id => document.getElementById(id);
  // Presentation only. Keep all connection fields and the active frame mounted.
  const layout=el("v2-layout"), connectionPanel=el("v2-connection-panel");
  const connectionToggle=el("v2-connection-toggle");
  if(layout&&connectionPanel&&connectionToggle){
    function setConnectionPanelExpanded(expanded){
      connectionPanel.hidden=!expanded;
      layout.dataset.connectionPanel=expanded?"expanded":"collapsed";
      connectionToggle.setAttribute("aria-expanded",String(expanded));
      connectionToggle.textContent=expanded?"收起连接面板":"展开连接面板";
    }
    connectionToggle.addEventListener("click",()=>{
      const expanded=connectionPanel.hidden;
      setConnectionPanelExpanded(expanded);
      if(expanded){
        const heading=el("v2-connection-heading");
        heading?.focus({preventScroll:true});
        if(window.matchMedia("(max-width: 760px)").matches){
          connectionPanel.scrollIntoView({block:"start"});
        }
        heading?.scrollIntoView({block:"nearest",inline:"nearest"});
      }
    });
    el("v2-close-connection-panel")?.addEventListener("click",()=>{
      setConnectionPanelExpanded(false);
      connectionToggle.focus();
    });
  }
  const store = (key, value) => localStorage.setItem(key, value);
  const read = key => localStorage.getItem(key)||"";
  const linkedDevice=new URLSearchParams(window.location.search||"");
  const initialDeviceId=String(linkedDevice.get("id")||"").trim();
  const tokenKey="rustdesk.console.token";
  const state = { token:localStorage.getItem(tokenKey)||sessionStorage.getItem(tokenKey)||"",captchaId:"",pendingMfa:null,ready:false,defaultsLoaded:false,
    pageFullscreen:false,autoConnect:Boolean(initialDeviceId),activeName:String(linkedDevice.get("name")||"").slice(0,160) };
  let accountEpoch=0;
  if(state.token)sessionStorage.setItem(tokenKey,state.token);
  const config = {
    host: el("v2-host"), key: el("v2-key"), id: el("v2-id")
  };
  config.host.value=read("custom-rendezvous-server")||read("rendezvous-server");
  config.key.value=read("key");
  config.id.value=initialDeviceId||read("remote-id")||read("id");
  const serverSettings=el("v2-server-settings");
  serverSettings.open=!initialDeviceId;
  if(initialDeviceId){
    window.addEventListener("pageshow",()=>{serverSettings.open=false;});
  }
  function updateDeviceIdentity(){
    if(!firstClientInUse)firstClient.title=state.activeName||"RustDesk 远程桌面";
  }
  config.id.addEventListener("input",()=>{state.activeName="";state.autoConnect=false;updateDeviceIdentity();});
  el("v2-webrtc").checked=sessionStorage.getItem("rustdesk.webclient.webrtc")!=="N";
  function message(text){el("v2-message").textContent=text;}
  const stage=document.querySelector(".stage");
  const firstClient=el("v2-native-client");
  const sessionTabs=el("v2-session-tabs");
  const sessionPanels=el("v2-session-panels");
  const emptySession=el("v2-empty-session");
  const sessions=new Map();
  const modes={desktop:{route:"connect",label:"桌面"},file:{route:"file-transfer",label:"文件"},camera:{route:"view-camera",label:"摄像"},terminal:{route:"terminal",label:"终端"},adminTerminal:{route:"terminal-admin",label:"管理员终端"}};
  const modeButtons=Object.fromEntries(Object.keys(modes).map(mode=>[mode,el("v2-mode-"+mode)]));
  let selectedMode="desktop";
  function renderModeTabs(){
    for(const [mode,button] of Object.entries(modeButtons)){
      button.setAttribute("aria-selected",String(mode===selectedMode));
    }
  }
  let firstClientInUse=false;
  let activeSessionKey="";
  updateDeviceIdentity();
  function resetPerformanceStatus(text){
    performanceStatus.textContent=text;
    delete performanceStatus.dataset.slow;
    performanceStatus.title="";
  }
  function showSession(key){
    const chosen=sessions.get(key);
    if(!chosen)return;
    if(activeSessionKey!==key)resetClipboardInteraction();
    activeSessionKey=key;
    resetPerformanceStatus("连接后显示帧率与浏览器视频处理时间。");
    config.id.value=chosen.id;
    config.host.value=chosen.host;
    config.key.value=chosen.key;
    el("v2-webrtc").checked=chosen.webrtc;
    state.activeName=chosen.name;
    selectedMode=chosen.mode;
    renderModeTabs();
    for(const [sessionKey,session] of sessions){
      session.frame.classList.toggle("session-inactive",sessionKey!==key);
    }
    emptySession.hidden=true;
    renderSessionTabs();
    syncClipboardSession();
    syncFullscreen();
    if(chosen.mode==="desktop"){
      try{chosen.frame.contentWindow?.focus?.();}catch{}
    }
  }
  function closeSession(key){
    const session=sessions.get(key);
    if(!session)return;
    if(clipboardTransfer?.busy&&clipboardTransfer.source===session.frame.contentWindow)
      cancelClipboardDownload("远程连接已关闭，下载已取消。");
    sessions.delete(key);
    try{session.frame.contentWindow?.__rustdeskClipboardAccess?.disable();}catch{}
    if(session.frame===firstClient){
      firstClient.src="about:blank";
      firstClient.classList.add("session-inactive");
      firstClientInUse=false;
    }else{
      session.frame.remove();
    }
    if(activeSessionKey===key){
      activeSessionKey="";
      const next=sessions.keys().next().value;
      if(next)showSession(next);
      else {
        resetClipboardInteraction();
        emptySession.hidden=false;renderSessionTabs();syncClipboardSession();
      }
      if(!sessions.size||nativeFullscreen)void exitFullscreen();
    }else renderSessionTabs();
    message(sessions.size?"已断开："+session.name:"当前连接已关闭，可以创建新的连接标签。");
    if(!sessions.size)resetPerformanceStatus("连接远程设备后显示画面性能。");
  }
  function renderSessionTabs(){
    sessionTabs.replaceChildren();
    sessionTabs.hidden=false;
    if(sessions.size===0){
      const newTab=document.createElement("button");
      newTab.type="button";
      newTab.className="session-tab-new";
      newTab.textContent="＋ 新建连接";
      newTab.title="创建远程连接标签";
      newTab.setAttribute("role","tab");
      newTab.setAttribute("aria-selected","true");
      newTab.addEventListener("click",()=>{
        if(config.host.value.trim()&&config.id.value.trim())connectToDevice(selectedMode);
        else {config.id.focus();message("请选择或输入设备 ID 后发起连接。");}
      });
      sessionTabs.append(newTab);
      return;
    }
    for(const [key,session] of sessions){
      const slot=document.createElement("span");
      slot.className="session-tab-slot";
      const tab=document.createElement("button");
      tab.type="button";
      tab.className="session-tab";
      tab.textContent=session.name+" · "+modes[session.mode].label;
      tab.title=session.name+" · "+session.id+" · "+modes[session.mode].label;
      tab.setAttribute("role","tab");
      tab.setAttribute("aria-selected",String(key===activeSessionKey));
      tab.addEventListener("click",()=>showSession(key));
      const close=document.createElement("button");
      close.type="button";
      close.className="session-tab-close";
      close.textContent="×";
      close.title="断开此远程连接";
      close.setAttribute("aria-label","断开 "+session.name);
      close.addEventListener("click",()=>closeSession(key));
      slot.append(tab,close);
      sessionTabs.append(slot);
    }
  }
  function watchClient(frame){
    frame.addEventListener("load",()=>{
      state.ready=true;
      el("engine-state").textContent="RustDesk 操作界面已加载";
      el("engine-state").classList.add("ready");
      try{
        frame.contentWindow.addEventListener("keydown",event=>{
          if(event.key==="Escape"&&(state.pageFullscreen||nativeFullscreen))exitFullscreen();
        },true);
      }catch{}
      try{
        frame.contentWindow?.addEventListener("hashchange",()=>{
          const hash=String(frame.contentWindow.location?.hash||"");
          if(/^#\/?(?:home)?\/?$/.test(hash)&&frame.contentWindow.__rustdeskNativeSessionSeen){
            window.__rustdeskOnSessionClosed(frame.contentWindow,frame.contentWindow.__rustdeskNativeSessionSeen);
          }
        });
      }catch{}
      syncFullscreen();
      syncClipboardSession();
      const active=sessions.get(activeSessionKey);
      if(active?.frame===frame&&active.mode==="desktop"){
        try{frame.contentWindow?.focus?.();}catch{}
      }
    });
  }
  watchClient(firstClient);
  const stageDropMask=document.createElement("div");
  stageDropMask.className="webclient-stage-drop";
  stageDropMask.textContent="将文件放到这里，上传至远程设备";
  stageDropMask.hidden=true;
  stage.append(stageDropMask);
  const isFileDrag=event=>[...(event.dataTransfer?.types||[])].includes("Files");
  stage.addEventListener("dragover",event=>{
    if(!isFileDrag(event))return;
    event.preventDefault();
    if(event.dataTransfer)event.dataTransfer.dropEffect="copy";
    const session=sessions.get(activeSessionKey);
    stageDropMask.textContent=session?.mode==="desktop"&&clipboardEnabled
      ?"将文件放到这里，通过剪贴板粘贴到远程设备"
      :"将文件放到这里，上传至远程设备";
    stageDropMask.hidden=false;
  });
  stage.addEventListener("dragleave",event=>{
    if(!stage.contains?.(event.relatedTarget))stageDropMask.hidden=true;
  });
  stage.addEventListener("drop",event=>{
    if(!isFileDrag(event))return;
    event.preventDefault();
    stageDropMask.hidden=true;
    const session=sessions.get(activeSessionKey);
    if(session?.mode==="desktop"&&clipboardEnabled){
      try{
        const accepted=session.frame.contentWindow?.__rustdeskClipboardAccess?.offerFiles?.(
          [...event.dataTransfer.files],true);
        if(accepted){
          message("已将文件交给远程剪贴板，等待远程设备确认。");
          return;
        }
      }catch(error){message("通过剪贴板发送文件失败："+error.message);return;}
    }
    if(!session||session.mode!=="file"){
      message("远程文件剪贴板尚未准备好，可切换到文件传输标签上传。");
      return;
    }
    try{
      const receive=session.frame.contentWindow?.__rustdeskReceiveFiles;
      if(typeof receive!=="function"){
        message("远程文件管理器正在初始化，请连接成功后重试。");
        return;
      }
      receive([...event.dataTransfer.files],false);
    }catch(error){message("上传文件失败："+error.message);}
  });
  const clipboardButton=el("v2-clipboard-toggle");
  const clipboardFileButton=el("v2-clipboard-select-files");
  const clipboardFileInput=el("v2-clipboard-input");
  const clipboardPasteButton=el("v2-clipboard-paste-text");
  const clipboardTextInput=el("v2-clipboard-text-input");
  const clipboardTextSendButton=el("v2-clipboard-text-send");
  const clipboardCopyButton=el("v2-clipboard-copy");
  const clipboardDownloadButton=el("v2-download-clipboard");
  const clipboardStatus=el("v2-clipboard-status");
  const performanceStatus=el("v2-performance-status");
  const progressPanel=el("v2-clipboard-progress-panel");
  stage.append(progressPanel);
  const progressTitle=el("v2-clipboard-progress-title");
  const progressFile=el("v2-clipboard-progress-file");
  const progressBar=el("v2-clipboard-progress-bar");
  const progressStats=el("v2-clipboard-progress-stats");
  const progressCancel=el("v2-clipboard-progress-cancel");
  const progressMinimize=el("v2-clipboard-progress-minimize");
  const progressClose=el("v2-clipboard-progress-close");
  let clipboardTransfer=null;
  let clipboardEnabled=true,clipboardReadGranted=false,pendingRemoteText=null;
  let clipboardEpoch=0,fileSelectionContext=null;
  function clipboardContext(){
    return {session:clipboardSession(),epoch:clipboardEpoch};
  }
  function currentClipboardContext(context){
    return !!context?.session&&clipboardEnabled&&context.epoch===clipboardEpoch&&context.session===clipboardSession();
  }
  function resetClipboardInteraction(){
    clipboardEpoch++;
    pendingRemoteText=null;
    fileSelectionContext=null;
    clipboardCopyButton.hidden=true;
    clipboardTextInput.value="";
    clipboardTextInput.hidden=true;
    clipboardTextSendButton.hidden=true;
    setClipboardStatus(clipboardEnabled?"剪贴板共享已开启。":"剪贴板共享已关闭。");
  }
  let progressDismissed=false,progressTimer=null;
  function clearProgressTimer(){
    if(progressTimer!==null)window.clearTimeout?.(progressTimer);
    progressTimer=null;
  }
  function dismissProgress(){
    clearProgressTimer();
    progressDismissed=true;
    progressPanel.hidden=true;
  }
  function scheduleProgressDismiss(){
    clearProgressTimer();
    progressTimer=window.setTimeout?.(()=>{
      if(!clipboardTransfer?.busy)progressPanel.hidden=true;
      progressTimer=null;
    },5500);
  }
  progressClose.addEventListener("click",dismissProgress);
  const formatBytes=value=>{
    const bytes=Math.max(0,Number(value)||0);
    if(bytes<1024)return bytes+" B";
    const unit=bytes<1024*1024?"KB":"MB",divisor=unit==="KB"?1024:1048576;
    return (bytes/divisor).toFixed(1)+" "+unit;
  };
  function updateDownloadProgress({title,file,received,total,stats,complete=false}){
    if(!progressDismissed)progressPanel.hidden=false;
    if(title)progressTitle.textContent=title;
    if(file)progressFile.textContent=file;
    if(typeof received==="number"&&typeof total==="number"){
      const percent=total<=0?(complete?100:0):Math.min(100,Math.floor(received/total*100));
      progressBar.value=percent;
      progressBar.setAttribute("aria-valuenow",String(percent));
    }
    if(stats)progressStats.textContent=stats;
    if(complete){progressBar.value=100;progressBar.setAttribute("aria-valuenow","100");}
  }
  function cancelClipboardDownload(text){
    const task=clipboardTransfer;
    if(!task?.busy)return;
    task.busy=false;
    try{task.source?.__rustdeskClipboardAccess?.cancelRemoteFiles?.();}catch{}
    progressCancel.hidden=true;
    updateDownloadProgress({title:"剪贴板下载已取消",stats:text||"已取消下载，远程桌面可以继续使用。"});
    clipboardDownloadButton.disabled=false;
    scheduleProgressDismiss();
  }
  progressCancel.addEventListener("click",()=>cancelClipboardDownload());
  progressMinimize.addEventListener("click",()=>{
    const collapsed=progressPanel.dataset.collapsed!=="true";
    progressPanel.dataset.collapsed=String(collapsed);
    progressMinimize.textContent=collapsed?"展开":"收起";
    progressMinimize.setAttribute("aria-expanded",String(!collapsed));
  });
  const clipboardAPI=()=>window.navigator?.clipboard;
  function clipboardSession(){
    const session=sessions.get(activeSessionKey);
    return session&&["desktop","camera"].includes(session.mode)?session:null;
  }
  function setClipboardStatus(text){clipboardStatus.textContent=text;}
  window.__rustdeskRemotePerformance=(stats,source)=>{
    const active=sessions.get(activeSessionKey);
    if(!active||active.frame.contentWindow!==source)return;
    const fps=Number(stats?.display_fps??stats?.fps??0);
    const received=Number(stats?.received_fps??fps);
    const decoded=Number(stats?.decoded_fps??fps);
    const decode=Number(stats?.decode_ms||0),render=Number(stats?.render_ms||0);
    const buffer=Number(stats?.buffered_bytes||0);
    const queue=Number(stats?.decode_queue||0),dropped=Number(stats?.dropped_frames||0);
    const transport=stats?.transport==="WebRTC"?"WebRTC":"WebSocket";
    const codec=String(stats?.codec||"VP9").toUpperCase();
    const decoder=String(stats?.decoder||"").startsWith("WebCodecs")
      ?String(stats.decoder):"WebAssembly";
    const directVideoFrame=decoder.includes("直接显示");
    performanceStatus.textContent="画面性能："+transport+" · "+codec+" / "+decoder+
      " · 显示 "+fps.toFixed(1)+" 帧/秒 · 解码 "+decode.toFixed(1)+
      " 毫秒 · "+(directVideoFrame?"提交画面":"绘制")+" "+render.toFixed(1)+" 毫秒"+
      (dropped>0?" · 跳过绘制 "+dropped+" 帧":"")+
      (buffer>0?" · 待发送 "+formatBytes(buffer):"");
    performanceStatus.dataset.slow=String(decode+render>33||queue>3||dropped>received);
    performanceStatus.title="接收 "+received.toFixed(1)+" 帧/秒；解码完成 "+
      decoded.toFixed(1)+" 帧/秒；实际显示 "+fps.toFixed(1)+
      " 帧/秒；解码排队 "+queue+" 帧；跳过绘制 "+dropped+
      " 帧；视频接收速率 "+Number(stats?.encoded_kbps||0)+" kbit/s。"+
      (directVideoFrame?" 提交时间不包括 Flutter 内部的图像导入与绘制。":"");
  };

  function currentClipboardBridge(){
    return clipboardSession()?.frame.contentWindow?.__rustdeskClipboardAccess;
  }
  function showManualClipboardInput(){
    clipboardTextInput.hidden=false;
    clipboardTextSendButton.hidden=false;
    clipboardTextInput.focus();
  }
  function sendTextToRemote(text){
    const value=String(text||"");
    if(!value){setClipboardStatus("本机剪贴板没有文本，请先复制文本。");return false;}
    if(new TextEncoder().encode(value).byteLength>1024*1024){
      setClipboardStatus("粘贴的文本过长，最多允许 1 MiB。");
      return false;
    }
    const bridge=currentClipboardBridge();
    if(!clipboardEnabled||typeof bridge?.pasteText!=="function"){
      setClipboardStatus("请先连接远程桌面并开启剪贴板共享。");
      return false;
    }
    if(bridge.pasteText(value)!==true){
      setClipboardStatus("远程桌面尚未允许发送剪贴板文本。");
      return false;
    }
    setClipboardStatus("已将本机文本发送至远程设备，并执行粘贴。");
    clipboardTextInput.value="";
    clipboardTextInput.hidden=true;
    clipboardTextSendButton.hidden=true;
    return true;
  }
  window.__rustdeskReadHostClipboard=async source=>{
    const context=clipboardContext();
    if(!currentClipboardContext(context)||context.session.frame.contentWindow!==source)
      return {available:false};
    const api=clipboardAPI();
    if(typeof api?.readText!=="function")return {available:false};
    try{
      const text=await api.readText();
      if(!currentClipboardContext(context))return {available:false};
      clipboardReadGranted=true;
      return {available:true,text:String(text||"")};
    }catch{
      if(currentClipboardContext(context)){
        clipboardReadGranted=false;
        setClipboardStatus("浏览器没有授予剪贴板读取权限。可点击“粘贴本机文本”重试，或使用下方输入框。");
      }
      return {available:false};
    }
  };
  clipboardPasteButton.addEventListener("click",async()=>{
    if(!clipboardEnabled||!clipboardSession()){
      setClipboardStatus("请先连接远程桌面并开启剪贴板共享。");
      return;
    }
    const context=clipboardContext();
    const result=await window.__rustdeskReadHostClipboard(context.session.frame.contentWindow);
    if(!currentClipboardContext(context))return;
    if(result.available&&result.text){
      sendTextToRemote(result.text);
    }else{
      showManualClipboardInput();
      setClipboardStatus(result.available
        ?"本机剪贴板没有文本。可在输入框中粘贴或输入需要发送的内容。"
        :"请在输入框中粘贴本机文本，再点击“发送并粘贴”。");
    }
  });
  clipboardTextSendButton.addEventListener("click",()=>{
    sendTextToRemote(clipboardTextInput.value);
  });
  function syncClipboardSession(initialText){
    const active=clipboardSession();
    for(const [key,session] of sessions){
      try{
        const api=session.frame.contentWindow?.__rustdeskClipboardAccess;
        if(key===activeSessionKey&&active&&clipboardEnabled){
          api?.enable(typeof initialText==="string"?initialText:undefined);
        }else if(clipboardTransfer?.busy&&session.frame.contentWindow===clipboardTransfer.source){
          api?.suspendText?.();
        }else api?.disable();
      }catch{}
    }
    clipboardButton.setAttribute("aria-pressed",String(clipboardEnabled));
    clipboardButton.textContent=clipboardEnabled?"关闭剪贴板共享":"启用剪贴板共享";
    clipboardFileButton.disabled=!active||active.mode!=="desktop"||!clipboardEnabled;
    clipboardPasteButton.disabled=!active||active.mode!=="desktop"||!clipboardEnabled;
    if(!clipboardEnabled)clipboardCopyButton.hidden=true;
  }
  window.__rustdeskClipboardSendFailure=source=>{
    const current=clipboardSession();
    if(current?.frame.contentWindow===source)
      setClipboardStatus("无法将本机剪贴板内容发送至远程设备，请检查连接状态和剪贴板权限。");
  };
  window.__rustdeskFileClipboardPermission=(allowed,source)=>{
    const current=clipboardSession();
    if(!current||current.frame.contentWindow!==source)return;
    if(!allowed)setClipboardStatus(
      "远程设备已禁止文件传输，请在远程 RustDesk 的安全设置中允许文件传输。");
    else if(clipboardEnabled)setClipboardStatus(
      "远程设备允许文件传输，可以在远程资源管理器复制文件后下载。");
  };
  window.__rustdeskClipboardReady=source=>{
    const session=[...sessions.values()].find(item=>item.frame.contentWindow===source);
    if(session)syncClipboardSession();
  };
  clipboardFileButton.addEventListener("click",()=>{
    const context=clipboardContext();
    if(!currentClipboardContext(context)||context.session.mode!=="desktop")return;
    fileSelectionContext=context;
    clipboardFileInput.click();
  });
  clipboardFileInput.addEventListener("change",()=>{
    const context=fileSelectionContext;
    fileSelectionContext=null;
    const files=Array.from(clipboardFileInput.files||[]);
    if(files.length&&currentClipboardContext(context)){
      try{
        const supported=context.session.frame.contentWindow?.__rustdeskClipboardAccess?.offerFiles?.(files,true);
        setClipboardStatus(supported
          ?"已选择 "+files.length+" 个文件，正在发送至远程剪贴板。"
          :"远程文件剪贴板尚未准备好，请连接成功后重试。");
      }catch(error){setClipboardStatus("无法传输文件："+error.message);}
    }
    clipboardFileInput.value="";
  });
  async function enableClipboard(){
    clipboardEnabled=true;
    clipboardButton.setAttribute("aria-pressed","true");
    clipboardButton.textContent="关闭剪贴板共享";
    const context=clipboardContext();
    const api=clipboardAPI();
    let initialText;
    if(context.session&&typeof api?.readText==="function"){
      try{
        const text=await api.readText();
        if(!currentClipboardContext(context))return;
        initialText=text;
        clipboardReadGranted=true;
      }catch{
        if(!currentClipboardContext(context))return;
        clipboardReadGranted=false;
      }
    }
    if(!clipboardEnabled||context.epoch!==clipboardEpoch)return;
    syncClipboardSession(initialText);
    setClipboardStatus(clipboardReadGranted
      ?"剪贴板共享已开启，支持文本及资源管理器中的文件。"
      :"剪贴板共享已开启。浏览器可能要求授权，请使用 Ctrl+C / Ctrl+V 复制文本或文件。");
  }
  clipboardButton.addEventListener("click",async()=>{
    if(clipboardEnabled){
      cancelClipboardDownload("剪贴板共享已关闭，下载已取消。");
      clipboardEnabled=false;
      clipboardReadGranted=false;
      resetClipboardInteraction();
      syncClipboardSession();
      setClipboardStatus("剪贴板共享已关闭。");
    }else await enableClipboard();
  });
  clipboardCopyButton.addEventListener("click",async()=>{
    const context=clipboardContext(),text=pendingRemoteText;
    if(!text||!currentClipboardContext(context))return;
    const current=()=>currentClipboardContext(context)&&pendingRemoteText===text;
    try{
      if(!clipboardAPI()?.writeText)throw Error("浏览器未提供剪贴板写入接口");
      await clipboardAPI().writeText(text);
      if(!current())return;
      clipboardCopyButton.hidden=true;
      setClipboardStatus("远程文本已复制到本机剪贴板。");
    }catch(error){if(current())setClipboardStatus("无法复制远程文本："+error.message);}
  });
  window.__rustdeskReceiveRemoteClipboard=async(text,source)=>{
    const context=clipboardContext();
    if(!currentClipboardContext(context)||context.session.frame.contentWindow!==source)return;
    const value=String(text||"");
    pendingRemoteText=value;
    clipboardCopyButton.hidden=true;
    if(!value)return;
    const current=()=>currentClipboardContext(context)&&pendingRemoteText===value;
    try{
      if(!clipboardAPI()?.writeText)throw Error("当前浏览器不支持写入剪贴板");
      await clipboardAPI().writeText(value);
      if(!current())return;
      clipboardCopyButton.hidden=true;
      setClipboardStatus("远程文本已同步至本机剪贴板。");
    }catch{
      if(!current())return;
      clipboardCopyButton.hidden=false;
      setClipboardStatus("收到远程文本。点击“复制远程文本”后，浏览器将请求剪贴板权限。");
    }
  };
  window.__rustdeskClipboardFileStatus=(kind,detail,source)=>{
    const current=clipboardSession();
    const currentSession=!!current&&current.frame.contentWindow===source;
    const task=clipboardTransfer?.source===source?clipboardTransfer:null;
    if(!currentSession&&!task)return;
    if(kind==="remote-list"){
      if(detail&&currentSession)setClipboardStatus("检测到远程文件剪贴板，可点击右上角下载。");
    }else if(kind==="local-files"){
      if(currentSession)setClipboardStatus("已将 "+detail+" 个本地文件交给远程剪贴板。");
    }else if(kind==="start"&&task?.busy){
      task.total=Number(detail?.total||0);
      updateDownloadProgress({title:"正在下载剪贴板文件",file:"正在获取 "+Number(detail?.count||0)+" 个文件",
        received:0,total:task.total,stats:"正在连接远程文件服务。可以继续操作远程桌面。"});
    }else if(kind==="progress"&&task?.busy){
      const received=Number(detail?.overallReceived??detail?.received??0);
      const total=Number(detail?.overallTotal??detail?.total??task.total??0);
      const file=String(detail?.name||"远程文件");
      updateDownloadProgress({title:"正在下载剪贴板文件",file,received,total,
        stats:formatBytes(received)+" / "+formatBytes(total)+" · 文件 "+
          Number(detail?.index||1)+"/"+Number(detail?.count||1)+" · 可继续操作远程桌面"});
      if(currentSession)setClipboardStatus("正在下载 "+file+"："+(total?Math.floor(received/total*100):100)+"%");
    }else if(kind==="saving"&&task?.busy){
      updateDownloadProgress({title:"正在保存剪贴板文件",stats:"文件接收完成，正在准备浏览器下载。"});
    }else if(kind==="downloaded"&&task?.busy){
      updateDownloadProgress({title:"剪贴板文件下载完成",file:String(detail?.name||"远程文件"),
        stats:"已保存 "+Number(detail?.count||0)+" 个文件，可以继续远程操作。",complete:true});
      progressCancel.hidden=true;
      if(currentSession)setClipboardStatus("已下载 "+detail.count+" 个剪贴板文件。");
    }else if(kind==="cancelled"&&task?.busy){
      updateDownloadProgress({title:"剪贴板文件下载已取消",stats:"已取消下载，其他远程操作不受影响。"});
      progressCancel.hidden=true;
    }else if(kind==="unsupported-files"&&currentSession){
      setClipboardStatus("远程设备未确认文件剪贴板操作，请切换到“文件”标签上传。");
    }
  };
  clipboardDownloadButton.addEventListener("click",async()=>{
    const current=clipboardSession();
    if(!current){message("请先连接远程桌面或摄像会话。");return;}
    if(clipboardTransfer?.busy){
      progressDismissed=false;
      progressPanel.hidden=false;
      progressPanel.dataset.collapsed="false";
      progressMinimize.textContent="收起";
      progressMinimize.setAttribute("aria-expanded","true");
      return;
    }
    const context=clipboardContext();
    if(!clipboardEnabled)await enableClipboard();
    if(!currentClipboardContext(context))return;
    const source=current.frame.contentWindow;
    const remote=source?.__rustdeskClipboardAccess;
    if(typeof remote?.downloadRemoteFiles!=="function"){
      message("远程桌面剪贴板组件尚未初始化。");return;
    }
    const task={source,busy:true,total:0};
    clipboardTransfer=task;
    clearProgressTimer();
    progressDismissed=false;
    clipboardDownloadButton.disabled=true;
    progressCancel.hidden=false;
    progressPanel.dataset.collapsed="false";
    progressMinimize.textContent="收起";
    progressMinimize.setAttribute("aria-expanded","true");
    updateDownloadProgress({title:"正在获取剪贴板文件列表",file:"正在读取远程剪贴板",
      received:0,total:100,stats:"下载任务已开始，远程桌面仍可正常操作。"});
    try{
      const result=await remote.downloadRemoteFiles();
      if(clipboardTransfer===task&&task.busy){
        updateDownloadProgress({title:"剪贴板文件下载完成",file:result.name,
          stats:"已保存 "+result.count+" 个文件。",complete:true});
        progressCancel.hidden=true;
        message("已下载远程剪贴板文件："+result.name);
        scheduleProgressDismiss();
      }
    }catch(error){
      if(clipboardTransfer===task&&task.busy){
        const detail=String(error?.message||error);
        if(detail.includes("远程剪贴板中暂无文件")){
          dismissProgress();
          setClipboardStatus(detail);
        }else{
          updateDownloadProgress({title:"剪贴板文件下载失败",stats:detail});
          scheduleProgressDismiss();
        }
        progressCancel.hidden=true;
        message("下载剪贴板文件失败："+detail);
      }
    }finally{
      if(clipboardTransfer===task){
        task.busy=false;
        clipboardDownloadButton.disabled=false;
        if(!progressPanel.hidden)scheduleProgressDismiss();
        syncClipboardSession();
      }
    }
  });
  document.addEventListener("paste",event=>{
    if(!clipboardEnabled||event.target?.closest?.("input,textarea,select,[contenteditable]:not([contenteditable='false'])"))return;
    const current=clipboardSession();
    if(!current)return;
    const api=current.frame.contentWindow?.__rustdeskClipboardAccess;
    const files=Array.from(event.clipboardData?.files||[]);
    if(files.length){api?.offerFiles?.(files);return;}
    const text=event.clipboardData?.getData("text/plain");
    if(text)api?.sendLocal?.(text);
  },true);
  window.__rustdeskOnSessionClosed=(source,id)=>{
    const found=[...sessions].find(([,session])=>session.frame.contentWindow===source&&session.id===id);
    if(!found)return;
    window.setTimeout?.(()=>{
      if(sessions.get(found[0])===found[1])closeSession(found[0]);
    },0);
  };
  const pageFullscreenButton=el("v2-page-fullscreen"),screenFullscreenButton=el("v2-screen-fullscreen");
  const exitButton=el("v2-fullscreen-exit");
  let nativeFullscreen=false;
  async function lockNativeKeyboard(){
    try{await window.navigator?.keyboard?.lock?.();}
    catch{ /* Browser keyboard lock is optional. */ }
  }
  function unlockNativeKeyboard(){
    try{window.navigator?.keyboard?.unlock?.();}catch{}
  }
  function syncFullscreen(){
    const monitorFullscreen=document.fullscreenElement===stage;
    if(monitorFullscreen)state.pageFullscreen=false;
    else if(nativeFullscreen){
      nativeFullscreen=false;
      unlockNativeKeyboard();
    }
    stage.classList.toggle("webclient-native-fullscreen",nativeFullscreen&&monitorFullscreen);
    document.body.classList.toggle("webclient-page-fullscreen",state.pageFullscreen&&!monitorFullscreen);
    pageFullscreenButton.setAttribute("aria-pressed",String(state.pageFullscreen));
    screenFullscreenButton.setAttribute("aria-pressed",String(monitorFullscreen));
    exitButton.hidden=nativeFullscreen||!(state.pageFullscreen||monitorFullscreen);
    try{
      const frame=clipboardSession()?.frame||sessions.get(activeSessionKey)?.frame;
      frame?.contentWindow?.onFullscreenChanged?.(state.pageFullscreen||monitorFullscreen);
    }catch{}
  }
  window.__rustdeskIsFullscreen=()=>state.pageFullscreen||document.fullscreenElement===stage;
  window.__rustdeskSetFullscreen=(wanted,source)=>{
    const active=sessions.get(activeSessionKey);
    if(!active||active.frame.contentWindow!==source)
      return Promise.reject(Error("该会话当前未显示"));
    if(wanted){
      if(typeof stage.requestFullscreen!=="function")return Promise.reject(Error("浏览器不支持全屏"));
      nativeFullscreen=true;
      return Promise.resolve(stage.requestFullscreen({navigationUI:"hide"}))
        .then(async()=>{syncFullscreen();await lockNativeKeyboard();}).catch(error=>{
          nativeFullscreen=false;
          syncFullscreen();
          throw error;
        });
    }
    return exitFullscreen();
  };
  async function exitFullscreen(){
    if(document.fullscreenElement===stage){
      try{await document.exitFullscreen();}catch(error){message("退出全屏失败："+error.message);}
    }
    state.pageFullscreen=false;
    if(nativeFullscreen)unlockNativeKeyboard();
    nativeFullscreen=false;
    syncFullscreen();
  }
  pageFullscreenButton.addEventListener("click",async()=>{
    if(document.fullscreenElement===stage){await exitFullscreen();return;}
    nativeFullscreen=false;
    state.pageFullscreen=!state.pageFullscreen;
    syncFullscreen();
  });
  screenFullscreenButton.addEventListener("click",async()=>{
    if(document.fullscreenElement===stage){await exitFullscreen();return;}
    try{
      if(!stage.requestFullscreen)throw Error("当前浏览器不支持此功能");
      nativeFullscreen=false;
      await stage.requestFullscreen({navigationUI:"hide"});
      state.pageFullscreen=false;
      syncFullscreen();
    }catch(error){message("无法进入显示器全屏："+error.message);}
  });
  exitButton.addEventListener("click",exitFullscreen);
  document.addEventListener("fullscreenchange",syncFullscreen);
  document.addEventListener("keydown",event=>{
    if(event.key==="Escape"&&(state.pageFullscreen||nativeFullscreen)){
      exitFullscreen();
    }
  });
  syncFullscreen();
  function sanitize(s){return String(s===undefined||s===null?"":s).replace(/[&<>"']/g,ch=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[ch]));}
  async function request(path, method="GET", body){
    const epoch=accountEpoch,headers={"Accept":"application/json","Accept-Language":"zh-CN"};
    if(state.token)headers["api-token"]=state.token;
    if(body!==undefined)headers["Content-Type"]="application/json";
    const ctl=typeof AbortController==="function"?new AbortController():null,timer=ctl?window.setTimeout(()=>ctl.abort(),18000):null;
    try{
    const res=await fetch("/api/admin"+path,{method,headers,body:body===undefined?undefined:JSON.stringify(body),signal:ctl?.signal,credentials:"same-origin"});
    if(epoch!==accountEpoch)throw Error("登录状态已变更");
    let data={};try{data=await res.json();}catch{if(res.ok)throw Error("服务器返回的数据无法读取");}
    if(epoch!==accountEpoch)throw Error("登录状态已变更");
    if(!res.ok||typeof data.code==="number"&&data.code!==0){
      const error=Error(data.error||data.message||"HTTP "+res.status);
      error.httpStatus=res.status;error.apiCode=data.code;throw error;
    }
    return data.data===undefined?data:data.data;
    }catch(error){if(error.name==="AbortError")throw Error("请求超时");throw error;}finally{if(timer!==null)window.clearTimeout(timer);}
  }
  function gatewayStatus(error){
    return [502,503,504].includes(error?.httpStatus)?"服务暂不可用（HTTP "+error.httpStatus+"），请稍后重试。":"";
  }
  function ownerAvatar(peer){
    const span=document.createElement("span");span.className="webclient-user-avatar";span.setAttribute("aria-hidden","true");
    const initial=document.createElement("span");initial.textContent=Array.from(String(peer.owner_username||"U"))[0]?.toUpperCase()||"U";span.append(initial);
    const url=String(peer.owner_avatar||"");
    if(/^\/avatar\/[1-9][0-9]{0,19}\/[a-f0-9]{48}\.webp$/.test(url)||/^https:\/\/[^\s\\]+$/.test(url)){
      const image=document.createElement("img");image.alt="";image.loading="lazy";image.decoding="async";image.referrerPolicy="no-referrer";
      image.addEventListener("load",()=>{initial.style.visibility="hidden";},{once:true});
      image.addEventListener("error",()=>{initial.style.visibility="visible";image.remove();},{once:true});image.src=url;span.append(image);
    }
    return span;
  }
  function useDevice(id,name=""){
    config.id.value=id;
    state.activeName=String(name||"");
    state.autoConnect=false;
    updateDeviceIdentity();
    connectToDevice(selectedMode);
    window.scrollTo({top:0,behavior:"smooth"});
  }
  async function loadConnectionDefaults(){
    if(!state.token){
      if(!initialDeviceId&&!config.host.value.trim())serverSettings.open=true;
      return;
    }
    const epoch=accountEpoch;
    try{
      const server=await request("/config/server");
      if(epoch!==accountEpoch)return;
      if(!config.host.value.trim()&&server.id_server){
        config.host.value=String(server.id_server);
        store("custom-rendezvous-server",config.host.value);
      }
      if(!config.key.value.trim()&&server.key){
        config.key.value=String(server.key);
        store("key",config.key.value);
      }
    }catch(err){
      if(epoch!==accountEpoch)return;
      const gateway=gatewayStatus(err);
      message(gateway?"无法读取服务器信息："+gateway:"无法自动读取服务器信息，请手动填写连接设置。");
    }
    if(!initialDeviceId&&!config.host.value.trim())serverSettings.open=true;
  }
  function setDeviceStatus(dot,online){
    const label=online===true?"在线":online===false?"离线":"状态暂不可用";
    dot.className="device-status-dot "+(online===true?"online":online===false?"offline":"unknown");
    dot.setAttribute("role","img");
    dot.setAttribute("aria-label",label);
    dot.title=label;
  }
  async function enrichDeviceStatuses(indicators,current){
    if(!indicators.length)return;
    try{
      const details=await request("/geoip/lookup","POST",{
        device_ids:[...new Set(indicators.map(item=>item.id).filter(Boolean))].slice(0,256)
      });
      if(!current())return;
      const statuses=details.device_status||{};
      for(const {id,dot} of indicators)setDeviceStatus(dot,statuses[id]);
    }catch{/* Device lists remain usable when status lookup is unavailable. */}
  }
  let deviceLoadSequence=0,sharedPage=1,sharedTotal=0,sharedLoading=false;
  function syncSharedPager(){
    const pager=el("v2-shared-pager"),prev=el("v2-shared-prev"),next=el("v2-shared-next"),label=el("v2-shared-page");
    if(pager)pager.hidden=!state.token||sharedTotal<=100;
    if(prev)prev.disabled=sharedLoading||sharedPage<=1;if(next)next.disabled=sharedLoading||sharedPage*100>=sharedTotal;
    if(label)label.textContent=sharedPage+" / "+Math.max(1,Math.ceil(sharedTotal/100));
  }
  el("v2-shared-prev")?.addEventListener("click",()=>{if(!sharedLoading&&sharedPage>1){sharedPage--;loadDevices();}});
  el("v2-shared-next")?.addEventListener("click",()=>{if(!sharedLoading&&sharedPage*100<sharedTotal){sharedPage++;loadDevices();}});
  async function loadDevices(){
    const sequence=++deviceLoadSequence,token=state.token;
    const current=()=>sequence===deviceLoadSequence&&token===state.token;
    const info=el("shared-info"),list=el("shared-items"),login=el("shared-login");
    info.textContent="正在读取共享设备…";
    list.replaceChildren();
    if(!state.token){
      sharedPage=1;sharedTotal=0;sharedLoading=false;syncSharedPager();login.hidden=false; info.textContent="登录后可查看联系人和群组公开的设备。";return;
    }
    sharedLoading=true;
    syncSharedPager();
    try {
      const result=await request("/shared_devices/list?page="+sharedPage+"&page_size=100");
      if(!current())return;
      sharedTotal=Number(result.total)||0;
      const last=Math.max(1,Math.ceil(sharedTotal/100));if(sharedPage>last){sharedPage=last;return loadDevices();}
      syncSharedPager();login.hidden=true;
      const devices=result.list||[];
      const indicators=[];
      list.replaceChildren();
      info.textContent=result.total?"共 "+result.total+" 台共享设备":"暂无共享设备";
      for(const item of devices){
        const card=document.createElement("div");card.className="device";
        const left=document.createElement("span");left.className="device-description";
        const title=document.createElement("a");
        title.href="/_admin/#/overview?entity=device&value="+encodeURIComponent(item.id||"");
        title.title="查看设备信息";
        title.className="device-details-link";
        const dot=document.createElement("span");
        setDeviceStatus(dot,undefined);
        indicators.push({id:String(item.id||""),dot});
        title.append(dot,document.createTextNode(item.alias||item.hostname||item.id||"未命名设备"));
        const sub=document.createElement("small");
        const sources=(item.sources||[]).map(x=>(x.type==="contact"?"联系人":"群组")+"："+x.name).join(" · ");
        sub.append(document.createTextNode((item.id||"")+" · "));
        if(item.owner_username){
          const owner=document.createElement("a");
          owner.href="/_admin/#/overview?entity=user&value="+encodeURIComponent(item.owner_username);
          owner.className="webclient-user-link";owner.append(ownerAvatar(item),document.createTextNode(item.owner_username));
          owner.title="查看所属用户信息";
          sub.append(owner);
        }
        if(sources)sub.append(document.createTextNode(" · "+sources));
        left.append(title,sub);
        const connect=document.createElement("button");connect.type="button";connect.className="device-connect";
        connect.textContent="选中连接";connect.setAttribute("aria-label","选择设备 "+String(item.id||""));
        connect.addEventListener("click",()=>useDevice(item.id,item.alias||item.hostname||""));
        card.append(left,connect);
        list.append(card);
      }
      sharedLoading=false;
      syncSharedPager();
      await enrichDeviceStatuses(indicators,current);
    }catch(e){
      if(!current())return;
      if(e.apiCode===403||[401,403].includes(e.httpStatus)){
        changeAccountToken("");
        if(localStorage.getItem(tokenKey)===token)localStorage.removeItem(tokenKey);
        info.textContent="登录已失效，请重新登录。";
        await Promise.allSettled([setupLoginOptions(),showCaptcha()]);return;
      }
      if(current())info.textContent="读取共享设备失败："+(gatewayStatus(e)||e.message);
    }finally{
      if(current()){sharedLoading=false;syncSharedPager();}
    }
  }
  let loginOptionsRequest=null;
  function fetchLoginOptions(){
    const epoch=accountEpoch;
    if(loginOptionsRequest?.epoch===epoch)return loginOptionsRequest.promise;
    const pending={epoch,promise:request("/login-options")};
    loginOptionsRequest=pending;
    const release=()=>{if(loginOptionsRequest===pending)loginOptionsRequest=null;};
    pending.promise.then(release,release);
    return pending.promise;
  }
  const loginOptionsFeedback=el("v2-login-options-feedback");
  const loginOptionsStatus=el("v2-login-options-status");
  const retryLoginOptions=el("v2-retry-login-options");
  let loginOptionsRetryEpoch=null;
  function hideLoginOptionsFeedback(){
    if(!loginOptionsFeedback)return;
    const restoreFocus=document.activeElement===retryLoginOptions&&!loginOptionsFeedback.hidden;
    loginOptionsFeedback.hidden=true;
    if(restoreFocus)el("v2-console-login")?.focus();
  }
  retryLoginOptions?.addEventListener("click",async()=>{
    const epoch=accountEpoch;
    if(state.token||loginOptionsFeedback.hidden||loginOptionsRetryEpoch===epoch)return;
    loginOptionsRetryEpoch=epoch;
    retryLoginOptions.setAttribute("aria-disabled","true");
    loginOptionsStatus.textContent="正在重新读取登录方式…";
    try{await Promise.all([setupLoginOptions(),showCaptcha()]);}
    finally{
      if(loginOptionsRetryEpoch===epoch){
        loginOptionsRetryEpoch=null;
        retryLoginOptions.removeAttribute("aria-disabled");
      }
    }
  });
  async function setupLoginOptions(){
    const epoch=accountEpoch;
    try {
      const options=await fetchLoginOptions();
      if(epoch!==accountEpoch)return;
      const sso=el("sso-login-link");
      sso.hidden=!Array.isArray(options.ops)||options.ops.length===0;
      el("shared-login-form").hidden=!!options.disable_pwd;
      if(options.disable_pwd){
        if(sso.hidden)el("shared-info").textContent="密码登录已关闭，请在控制台使用通行密钥登录。";
      }
      hideLoginOptionsFeedback();
    }catch(err){
      if(epoch!==accountEpoch)return;
      if(loginOptionsFeedback&&gatewayStatus(err)){
        loginOptionsFeedback.hidden=false;
        loginOptionsStatus.textContent="无法读取登录方式：服务暂不可用（HTTP "+err.httpStatus+"）。";
        return;
      }
      hideLoginOptionsFeedback();
      message("无法获取登录方式："+err.message);
    }
  }
  let captchaSequence=0;
  async function showCaptcha(){
    const sequence=++captchaSequence;
    try{
      const options=await fetchLoginOptions();
      if(sequence!==captchaSequence)return;
      if(!options.need_captcha){state.captchaId="";el("v2-captcha").hidden=true;el("v2-captcha").querySelector('input[name="captcha_id"]').value="";return;}
      const data=(await request("/captcha")).captcha;
      if(sequence!==captchaSequence)return;
      state.captchaId=data.id;
      el("v2-captcha").hidden=false;
      el("v2-captcha-image").src=data.b64.startsWith("data:")?data.b64:"data:image/png;base64,"+data.b64;
      el("v2-captcha").querySelector('input[name="captcha_id"]').value=data.id;
      if(el("v2-captcha-text"))el("v2-captcha-text").value="";
    }catch{}
  }
  function connectToDevice(mode=selectedMode){
    const host=config.host.value.trim(),key=config.key.value.trim(),id=config.id.value.trim();
    if(!modes[mode])return;
    if(!host||!id){if(!host){serverSettings.open=true;config.host.focus();}else config.id.focus();message("请填写服务器和设备 ID");return;}
    const webrtc=el("v2-webrtc").checked;
    sessionStorage.setItem("rustdesk.webclient.webrtc",webrtc?"Y":"N");
    const sessionKey=host+"|"+id+"|"+mode;
    if(sessions.has(sessionKey)){
      const chosen=sessions.get(sessionKey);
      showSession(sessionKey);
      message(chosen.key!==key||chosen.webrtc!==webrtc?"已切换至现有连接。如需应用新的服务器设置，请先断开该连接。":"已切换至："+id);
      return;
    }
    store("custom-rendezvous-server",host);store("rendezvous-server",host);
    store("key",key);store("id",id);store("remote-id",id);
    let frame;
    if(!firstClientInUse){
      frame=firstClient;
      firstClientInUse=true;
    }else{
      frame=document.createElement("iframe");
      frame.className="native-client session-inactive";
      frame.setAttribute("allow","fullscreen; clipboard-read; clipboard-write");
      frame.setAttribute("allowfullscreen","");
      watchClient(frame);
      sessionPanels.append(frame);
    }
    const session={id,host,key,webrtc,name:state.activeName||id,mode,frame};
    sessions.set(sessionKey,session);
    frame.title=session.name+" · "+modes[mode].label+" · RustDesk";
    frame.name="rustdesk-peer:"+id;
    Object.assign(frame.dataset,{rustdeskHost:host,rustdeskKey:key,rustdeskWebrtc:webrtc?"Y":"N"});
    frame.src="/webclient/#/"+modes[mode].route+"/"+encodeURIComponent(id);
    showSession(sessionKey);
    message("正在通过 RustDesk 连接："+id);
  }
  function attemptAutoConnect(){
    if(!state.autoConnect||!state.defaultsLoaded||!config.host.value.trim())return;
    state.autoConnect=false;
    connectToDevice();
  }
  for(const [mode,button] of Object.entries(modeButtons)){
    button.addEventListener("click",()=>{
      selectedMode=mode;
      renderModeTabs();
      if(activeSessionKey||(config.host.value.trim()&&config.id.value.trim()))connectToDevice(mode);
    });
  }
  renderModeTabs();
  renderSessionTabs();
  el("connect-form").addEventListener("submit",e=>{e.preventDefault();state.autoConnect=false;connectToDevice();});
  el("v2-disconnect").addEventListener("click",()=>{
    if(activeSessionKey)closeSession(activeSessionKey);
    else message("当前没有活动的远程连接。");
  });
  el("v2-clear-password").addEventListener("click",()=>{
    const id=config.id.value.trim(),host=config.host.value.trim();
    if(!id||!host){message("请先填写服务器和设备 ID。");return;}
    const storageKey="rustdesk.webclient.credentials.v1:"+
      JSON.stringify([host.toLowerCase(),id]);
    const existed=localStorage.getItem(storageKey)!==null;
    localStorage.removeItem(storageKey);
    try{
      const peers=JSON.parse(localStorage.getItem("peers")||"{}");
      if(peers[id]&&typeof peers[id]==="object"){
        delete peers[id].password;
        peers[id].remember=false;
        localStorage.setItem("peers",JSON.stringify(peers));
      }
    }catch{}
    for(const session of sessions.values()){
      if(session.id!==id||session.host.toLowerCase()!==host.toLowerCase())continue;
      try{session.frame.contentWindow?.setByName?.("forget_password","");}catch{}
    }
    message(existed?"已清除该设备保存的密码。":"当前设备没有已保存的密码。");
  });
  el("v2-refresh").addEventListener("click",loadDevices);
  let lookupSequence=0;
  async function searchDevices(){
    const term=el("v2-device-query").value.trim(),target=el("v2-device-results");
    const sequence=++lookupSequence,token=state.token;
    if(term.length<2){target.textContent="请至少输入两个字符以搜索设备。";return;}
    if(!state.token){target.textContent="登录后可搜索名下设备及共享设备。";return;}
    target.textContent="正在搜索设备…";
    try{
      const results=await Promise.allSettled([
        request("/my/peer/list?page=1&page_size=30&keyword="+encodeURIComponent(term)),
        request("/shared_devices/list?page=1&page_size=30&search="+encodeURIComponent(term))
      ]);
      if(sequence!==lookupSequence||token!==state.token)return;
      const failed=results.filter(result=>result.status==="rejected");
      if(failed.length===results.length)throw (failed.find(result=>gatewayStatus(result.reason))||failed[0]).reason;
      const devices=new Map();
      for(const peer of results.flatMap(result=>result.status==="fulfilled"?result.value?.list||[]:[])){
        if(peer.id&&!devices.has(String(peer.id)))devices.set(String(peer.id),peer);
      }
      const found=[...devices.values()];
      const indicators=[];
      target.replaceChildren();
      if(failed.length){
        const warning=document.createElement("div");
        warning.setAttribute("role","status");
        warning.textContent=(results[0].status==="rejected"?"暂时无法搜索名下设备，以下为共享设备搜索结果。":"暂时无法搜索共享设备，以下为名下设备搜索结果。")+(gatewayStatus(failed[0].reason)||"");
        target.append(warning);
      }
      if(!found.length){
        if(!failed.length)target.textContent="没有找到匹配的设备，请尝试其他信息。";
        else{
          const empty=document.createElement("div");empty.textContent="当前可用的设备列表中没有匹配项。";
          target.append(empty);
        }
        return;
      }
      for(const peer of found){
        const row=document.createElement("div");row.className="webclient-search-result";
        const detail=document.createElement("a");
        detail.href="/_admin/#/overview?entity=device&value="+encodeURIComponent(peer.id);
        detail.className="webclient-search-detail";
        detail.title="查看设备信息";
        const indicator=document.createElement("span");
        setDeviceStatus(indicator,undefined);
        indicators.push({id:String(peer.id),dot:indicator});
        detail.append(indicator,document.createTextNode(peer.alias||peer.hostname||peer.id));
        const meta=document.createElement("small");
        meta.textContent=[peer.id,peer.hostname,peer.os].filter(Boolean).join(" · ");
        if(peer.owner_username)meta.append(document.createTextNode(" · "),ownerAvatar(peer),document.createTextNode(peer.owner_username));
        const label=document.createElement("span");label.className="webclient-search-description";label.append(detail,meta);
        const choose=document.createElement("button");
        choose.type="button";choose.className="secondary";choose.textContent="选择此设备";
        choose.addEventListener("click",()=>useDevice(peer.id,peer.alias||peer.hostname||""));
        row.append(label,choose);target.append(row);
      }
      await enrichDeviceStatuses(indicators,()=>sequence===lookupSequence&&token===state.token);
    }catch(error){
      if(sequence===lookupSequence&&token===state.token)target.textContent="设备搜索失败："+(gatewayStatus(error)||error.message);
    }
  }
  el("v2-search-device").addEventListener("click",searchDevices);
  el("v2-device-query").addEventListener("input",()=>{
    lookupSequence++;
    el("v2-device-results").replaceChildren();
  });
  el("v2-device-query").addEventListener("keydown",event=>{
    if(event.key==="Enter"&&!event.isComposing&&event.keyCode!==229){
      event.preventDefault();searchDevices();
    }
  });
  function loginReturnPath(){
    const id=config.id.value.trim();if(!id)return "/webclient2/";
    const params=new URLSearchParams({id});if(state.activeName)params.set("name",state.activeName);
    return "/webclient2/?"+params.toString();
  }
  for(const link of [el("sso-login-link"),el("v2-console-login")])link?.addEventListener("click",()=>{
    const target=loginReturnPath();sessionStorage.setItem("rustdesk.console.return",target);
    link.href="/_admin/#/login?return=webclient2"+(target.includes("?")?"&"+target.split("?")[1]:"");
  });
  function setMfa(pending){
    state.pendingMfa=pending;
    const passwordFields=el("v2-password-fields"),mfa=el("v2-mfa-fields"),code=el("v2-mfa-code");
    if(passwordFields){passwordFields.hidden=!!pending;for(const input of passwordFields.querySelectorAll("input"))input.disabled=!!pending;}
    if(mfa)mfa.hidden=!pending;
    if(code){code.disabled=!pending;code.required=!!pending;code.value="";if(pending)code.focus();}
    if(pending){const label=el("v2-mfa-label");if(label)label.textContent=pending.method==="email_check"?"邮箱验证码":"动态验证码或一次性恢复码";}
    if(el("v2-login-submit"))el("v2-login-submit").textContent=pending?"完成双重认证":"登录以查看共享设备";
  }
  el("v2-mfa-cancel")?.addEventListener("click",()=>{setMfa(null);showCaptcha();});
  el("v2-captcha-refresh")?.addEventListener("click",showCaptcha);
  function changeAccountToken(token){
    if(token===state.token)return false;
    const previous=state.token;
    state.token=token;accountEpoch++;setMfa(null);captchaSequence++;lookupSequence++;deviceLoadSequence++;
    sharedPage=1;sharedTotal=0;sharedLoading=false;syncSharedPager();state.captchaId="";
    el("shared-items").replaceChildren();el("v2-device-results").replaceChildren();el("shared-login").hidden=!!token;
    if(el("v2-pass"))el("v2-pass").value="";
    if(previous){
      const hadSessions=sessions.size>0;
      for(const key of [...sessions.keys()])closeSession(key);
      state.activeName="";state.autoConnect=false;config.id.value="";el("v2-device-query").value="";updateDeviceIdentity();
      localStorage.removeItem("remote-id");localStorage.removeItem("id");
      if(hadSessions)message("登录账户已变更，原账户的远程连接已断开。");
    }
    if(token)sessionStorage.setItem(tokenKey,token);else sessionStorage.removeItem(tokenKey);
    return true;
  }
  async function refreshAccountDevices(){
    const epoch=accountEpoch;await loadConnectionDefaults();if(epoch!==accountEpoch)return;
    state.defaultsLoaded=true;attemptAutoConnect();return loadDevices();
  }
  el("shared-login-form").addEventListener("submit",async e=>{
    e.preventDefault();
    const form=e.currentTarget;
    const submit=form.querySelector("button[type=submit]");if(submit.disabled)return;submit.disabled=true;
    const epoch=accountEpoch;
    try{
      const body=Object.fromEntries(new FormData(form).entries()),pending=state.pendingMfa;
      const payload=pending?{username:pending.username,secret:pending.secret,type:pending.method==="email_check"?"email_code":"tfa_code",tfaCode:String(body.code||"").trim(),verificationCode:String(body.code||"").trim(),platform:"web"}:{...body,platform:"web"};
      const result=await request("/login","POST",payload);
      if(epoch!==accountEpoch||pending!==state.pendingMfa)return;
      if(result?.type==="tfa_check"||result?.type==="email_check"){
        if(!result.secret||!result.user?.name)throw Error("双重认证请求不完整");
        setMfa({username:result.user.name,secret:result.secret,method:result.tfa_type||result.type});
        if(el("v2-pass"))el("v2-pass").value="";
        el("shared-info").textContent="请输入验证码以完成登录";return;
      }
      if(!result?.token)throw Error("登录未返回令牌");
      changeAccountToken(result.token);localStorage.setItem(tokenKey,result.token);
      await refreshAccountDevices();
    }catch(err){if(epoch===accountEpoch){el("shared-info").textContent="登录失败："+err.message;if(!state.pendingMfa)await showCaptcha();}}
    finally{submit.disabled=false;}
  });
  window.addEventListener("storage",event=>{
    if(event.key!==tokenKey)return;
    const token=event.newValue||"";if(!changeAccountToken(token))return;
    if(token)refreshAccountDevices();
    else{loadDevices();setupLoginOptions();showCaptcha();}
  });
  localStorage.removeItem("access_token");
  refreshAccountDevices();
  if(initialDeviceId&&state.token){
    const epoch=accountEpoch;
    request("/my/directory/device?id="+encodeURIComponent(initialDeviceId)).then(info=>{
      if(epoch===accountEpoch&&config.id.value.trim()===initialDeviceId&&info?.id){
        state.activeName=String(info.alias||info.hostname||state.activeName||"").slice(0,160);
        const active=sessions.get(activeSessionKey);
        if(active?.id===initialDeviceId&&active.host===config.host.value.trim()){
          active.name=state.activeName||active.id;
          active.frame.title=active.name+" · "+modes[active.mode].label+" · RustDesk";
          renderSessionTabs();
        }else updateDeviceIdentity();
      }
    }).catch(()=>{});
  }
  if(!state.token){setupLoginOptions();showCaptcha();}
})();