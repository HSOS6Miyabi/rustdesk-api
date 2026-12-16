"use strict";

const MAX_ENTRIES = 4096;
const MAX_DOWNLOAD_BYTES = 512 * 1024 * 1024;
const BLOCK_BYTES = 64 * 1024;
const TRANSFER_IDLE_MS = 60000;
const MAX_RETIRED_JOBS = 1024;
const decoder = new TextDecoder();
const encoder = new TextEncoder();

function validRelativePath(path) {
  const text = String(path || "").replace(/\\/g, "/");
  const parts = text.split("/");
  if (!text || text.startsWith("/") || parts.some(part =>
    !part || part === "." || part === ".." || part.includes(":") || /[\x00-\x1f]/.test(part))) {
    throw new Error("Invalid file or directory name");
  }
  return text;
}

function baseName(path) {
  const pieces = String(path || "").replace(/\\/g, "/").split("/").filter(Boolean);
  return pieces[pieces.length - 1] || "download";
}

function little16(num) {
  return Uint8Array.of(num & 255, (num >>> 8) & 255);
}
function little32(num) {
  return Uint8Array.of(num & 255, (num >>> 8) & 255, (num >>> 16) & 255, (num >>> 24) & 255);
}
function binary(...parts) {
  const size = parts.reduce((total, part) => total + part.byteLength, 0);
  const result = new Uint8Array(size);
  let offset = 0;
  for (const part of parts) {
    result.set(part, offset);
    offset += part.byteLength;
  }
  return result;
}

const crcTable = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let value = n;
    for (let i = 0; i < 8; i++) value = (value & 1) ? 0xedb88320 ^ (value >>> 1) : value >>> 1;
    table[n] = value >>> 0;
  }
  return table;
})();
function crc32(chunks) {
  let result = 0xffffffff;
  for (const chunk of chunks) {
    for (const byte of chunk) result = crcTable[(result ^ byte) & 255] ^ (result >>> 8);
  }
  return (result ^ 0xffffffff) >>> 0;
}

export function packageZip(entries) {
  const parts = [], directory = [];
  let offset = 0;
  for (const entry of entries) {
    const name = encoder.encode(validRelativePath(entry.name)+(entry.directory?"/":""));
    if (name.length > 65535) throw new Error("File name is too long");
    const chunks = entry.directory?[]:entry.chunks;
    const length = chunks.reduce((total, chunk) => total + chunk.byteLength, 0);
    const crc = crc32(chunks);
    const header = binary(little32(0x04034b50), little16(20), little16(0x0800),
      little16(0), little16(0), little16(0), little32(crc), little32(length),
      little32(length), little16(name.length), little16(0), name);
    parts.push(header);
    for (const chunk of chunks) parts.push(chunk);
    directory.push(binary(little32(0x02014b50), little16(20), little16(20),
      little16(0x0800), little16(0), little16(0), little16(0), little32(crc),
      little32(length), little32(length), little16(name.length), little16(0),
      little16(0), little16(0), little16(0), little32(entry.directory?16:0), little32(offset), name));
    offset += header.length + length;
  }
  const dirSize = directory.reduce((total, part) => total + part.length, 0);
  parts.push(...directory, binary(little32(0x06054b50), little16(0), little16(0),
    little16(entries.length), little16(entries.length), little32(dirSize),
    little32(offset), little16(0)));
  return new Blob(parts, {type:"application/zip"});
}

export class BrowserFileTransfer {
  constructor({send, emit, save, pendingBytes, message, decompress, idleTimeoutMs=TRANSFER_IDLE_MS}) {
    this.send = send;
    this.decompress=decompress || (async data=>data);
    this.emit = emit;
    this.save = save || this.downloadBlob.bind(this);
    this.pendingBytes = pendingBytes || (()=>0);
    this.message = message || (()=>{});
    this.handles = new Map();
    this.jobs = new Map();
    this.retiredJobs = new Set();
    this.idleTimeoutMs = Number.isFinite(idleTimeoutMs) && idleTimeoutMs > 0 ? idleTimeoutMs : TRANSFER_IDLE_MS;
    this.nextHandle = 1;
    this.closed = false;
  }

  sendChecked(message) {
    if(this.send(message)===false)throw new Error("File transfer message could not be sent");
  }

  isRetired(id) {
    return this.retiredJobs.has(id);
  }

  retire(job) {
    clearTimeout(job.idleTimer);
    this.jobs.delete(job.id);
    this.retiredJobs.add(job.id);
    if (this.retiredJobs.size > MAX_RETIRED_JOBS) {
      this.retiredJobs.delete(this.retiredJobs.values().next().value);
    }
  }

  watchDownload(job) {
    clearTimeout(job.idleTimer);
    job.idleTimer = setTimeout(()=>{
      this.fail(job,new Error("Remote file download timed out"));
    },this.idleTimeoutMs);
    job.idleTimer?.unref?.();
  }

  register(files, folder = false) {
    if (this.closed) return 0;
    const chosen = Array.from(files || []).filter(file => file && typeof file.slice === "function");
    if (!chosen.length) return 0;
    if (chosen.length > MAX_ENTRIES) throw new Error("Too many files in one transfer");
    const groups = [], folders = new Map();
    for (const file of chosen) {
      if(!Number.isSafeInteger(file.size)||file.size<0)throw new Error("Invalid selected file size");
      const relative = folder && file.webkitRelativePath ? validRelativePath(file.webkitRelativePath) :
        validRelativePath(file.name);
      const segments = relative.split("/");
      if(folder&&segments.length>1){
        const root=segments[0], path=validRelativePath(segments.slice(1).join("/"));
        let selection=folders.get(root);
        if(!selection){
          selection={name:root,folder:true,files:[],paths:new Set()};
          folders.set(root,selection);
          groups.push(selection);
        }
        if(selection.paths.has(path))throw new Error("Duplicate selected file path");
        selection.paths.add(path);
        selection.files.push({file,relative:path});
      }else{
        groups.push({name:relative,folder:false,files:[{file,relative:""}]});
      }
    }
    if(this.handles.size+groups.length>MAX_ENTRIES)
      throw new Error("Too many pending file selections");
    for(const selection of groups){
      const total=selection.files.reduce((n,item)=>n+item.file.size,0);
      if(!Number.isSafeInteger(total))throw new Error("Invalid selected file size");
    }
    for (const selection of groups) {
      delete selection.paths;
      const id = this.nextHandle++;
      this.handles.set(id, selection);
      const total = selection.files.reduce((n, item) => n + item.file.size, 0);
      this.emit("selected_files", {
        handleIndex:String(id),
        file:JSON.stringify({entry_type:selection.folder?0:4,
          name:selection.name,size:total,modified_time:0})
      });
    }
    return groups.length;
  }

  startUpload(request) {
    const id = Number(request.id), handle = Number(request.handle_index);
    const selected = this.handles.get(handle);
    if (!selected || !Number.isSafeInteger(id) || id <= 0 ||
        this.jobs.has(id) || this.closed) throw new Error("File upload is unavailable");
    if (this.jobs.size >= 8) throw new Error("Too many concurrent file transfers");
    const destination = String(request.to || "");
    if (!destination || destination.length > 4096) throw new Error("Invalid destination path");
    const files = selected.files.map(({file,relative})=>({
      file,
      path:selected.folder ? relative : "",
      entry_type:4, size:file.size, modified_time:Math.floor(file.lastModified / 1000) || 0
    }));
    if (files.length > MAX_ENTRIES) throw new Error("Too many uploaded files");
    const job = {id, direction:"upload", destination, files, fileIndex:0,
      sent:0, total:files.reduce((v,f)=>v+f.size,0), waiting:null, timer:null, cancelled:false};
    this.retiredJobs.delete(id);
    this.jobs.set(id,job);
    try {
      this.sendChecked({file_action:{receive:{
        id, path:destination,
        files:files.map(x=>({entry_type:4,name:x.path,is_hidden:false,
          size:x.size,modified_time:x.modified_time})),
        file_num:0, total_size:job.total
      }}});
    } catch (error) {
      this.jobs.delete(id);
      throw error;
    }
    this.handles.delete(handle);
    this.emit("update_folder_files",{info:JSON.stringify({
      id,num_entries:files.length,total_size:job.total
    })});
    this.runUpload(job).catch(error=>this.fail(job,error));
  }

  async runUpload(job) {
    for (let index = 0; index < job.files.length; index++) {
      if (job.cancelled || this.closed) return;
      const entry=job.files[index];
      job.fileIndex=index;
      const confirmed=new Promise((resolve,reject)=>{
        job.waiting={resolve,reject,index};
        job.timer=setTimeout(()=>reject(new Error("Remote file confirmation timed out")),30000);
      });
      let reply;
      try {
        this.sendChecked({file_response:{digest:{id:job.id,file_num:index,last_modified:entry.modified_time,
          file_size:entry.size,is_upload:true}}});
        reply=await confirmed;
      } finally {
        clearTimeout(job.timer);
        job.timer=null;
        job.waiting=null;
      }
      if (job.cancelled || this.closed) return;
      if (reply.skip) {
        job.sent+=entry.size;
        continue;
      }
      const resumeBlock=Number(reply.offset_blk??0);
      if(!Number.isSafeInteger(resumeBlock)||resumeBlock<0||resumeBlock>Math.ceil(entry.size/BLOCK_BYTES)){
        throw new Error("Invalid file resume offset");
      }
      const start=Math.min(entry.size,resumeBlock*BLOCK_BYTES);
      job.sent+=start;
      if(entry.size===0){
        this.sendChecked({file_response:{block:{id:job.id,file_num:index,
          data:new Uint8Array(),compressed:false,blk_id:0}}});
      }
      for (let offset=start,blk=resumeBlock;offset<entry.size;offset+=BLOCK_BYTES,blk++) {
        if (job.cancelled || this.closed) return;
        const slice=entry.file.slice(offset,Math.min(offset+BLOCK_BYTES,entry.size));
        const bytes=new Uint8Array(await slice.arrayBuffer());
        if(bytes.length!==Math.min(BLOCK_BYTES,entry.size-offset))
          throw new Error("Selected file could not be read completely");
        let buffered=this.pendingBytes(),lastProgress=Date.now();
        while (buffered > 256 * 1024 && !this.closed && !job.cancelled) {
          await new Promise(done=>setTimeout(done,16));
          const next=this.pendingBytes();
          if(next<buffered)lastProgress=Date.now();
          else if(Date.now()-lastProgress>=this.idleTimeoutMs)
            throw new Error("File upload stalled waiting for network capacity");
          buffered=next;
        }
        if (this.closed || job.cancelled) return;
        this.sendChecked({file_response:{block:{id:job.id,file_num:index,data:bytes,
          compressed:false,blk_id:blk}}});
        job.sent+=bytes.length;
        if(blk%8===0)this.progress(job,index);
        await new Promise(done=>setTimeout(done,0));
      }
    }
    if (job.cancelled || this.closed) return;
    this.sendChecked({file_response:{done:{id:job.id,file_num:job.files.length-1}}});
    this.progress(job,job.files.length-1);
    this.emit("job_done",{id:job.id,file_num:job.files.length-1,speed:0});
    this.retire(job);
    this.message("文件已发送至远程设备");
  }

  confirm(message) {
    const job=this.jobs.get(message?.id);
    if (!job || job.direction!=="upload" || !job.waiting ||
        job.waiting.index !== message.file_num) return;
    job.waiting.resolve(message);
  }

  startDownload(request) {
    const id=Number(request.id);
    if (!Number.isSafeInteger(id) || id<=0 || this.jobs.has(id) || this.closed)
      throw new Error("File download is unavailable");
    if (this.jobs.size>=8) throw new Error("Too many concurrent file transfers");
    const remote=String(request.path || "");
    if(!remote || remote.length>4096)throw new Error("Invalid remote file path");
    const job={id,direction:"download",remote,name:baseName(remote),entries:[],
      listed:false,total:0,received:0,cancelled:false,finishing:false,idleTimer:null};
    this.retiredJobs.delete(id);
    this.jobs.set(id,job);
    try {
      this.sendChecked({file_action:{send:{id,path:remote,file_num:Number(request.file_num||0),
        include_hidden:!!request.include_hidden}}});
      this.watchDownload(job);
    } catch (error) {
      this.jobs.delete(id);
      throw error;
    }
  }

  async receive(message) {
    const response=message?.file_response;
    if (!response) return false;
    const result=response.dir||response.digest||response.block||response.done||response.error;
    const job=result&&this.jobs.get(result.id);
    if(!job || job.direction!=="download")return false;
    if(job.finishing)return true;
    if(response.dir){
      if(job.listed)throw new Error("Duplicate file directory response");
      if(response.dir.entries.length>MAX_ENTRIES)throw new Error("Too many files in download");
      const names=new Set();
      job.entries=response.dir.entries.map(entry=>{
        const name=validRelativePath(entry.name||job.name);
        const size=Number(entry.size);
        if(names.has(name)||!Number.isSafeInteger(size)||size<0){
          throw new Error("Invalid downloaded file metadata");
        }
        names.add(name);
        return {name,size,modified_time:entry.modified_time,
          directory:entry.entry_type===0||entry.entry_type===2||entry.entry_type===3,
          chunks:[],received:0};
      });
      job.total=job.entries.reduce((value,item)=>value+item.size,0);
      const reserved=[...this.jobs.values()].reduce((size,item)=>
        size+(item.direction==="download"&&item!==job?item.total:0),job.total);
      if(reserved>MAX_DOWNLOAD_BYTES)throw new Error("Downloads exceed browser file size limit");
      job.listed=true;
      this.watchDownload(job);
      return true;
    }
    if(response.digest){
      const index=result.file_num;
      if(!job.entries[index])throw new Error("Unexpected downloaded file");
      this.sendChecked({file_action:{send_confirm:{id:job.id,file_num:index,offset_blk:0}}});
      this.watchDownload(job);
      return true;
    }
    if(response.block){
      const index=result.file_num;
      if(!job.entries[index])throw new Error("Unexpected downloaded block");
      const encoded=new Uint8Array(result.data);
      if(encoded.length>BLOCK_BYTES * 4)throw new Error("Invalid compressed file block");
      const bytes=result.compressed?await this.decompress(encoded):encoded;
      if(job.cancelled||this.closed||this.jobs.get(job.id)!==job)return true;
      const entry=job.entries[index];
      if(entry.directory || !bytes || bytes.length>BLOCK_BYTES * 2 ||
         entry.received+bytes.length>entry.size ||
         job.received+bytes.length>MAX_DOWNLOAD_BYTES)throw new Error("Invalid download payload");
      if(bytes.length){
        // Pack small wire blocks into bounded chunks rather than keeping a
        // separate object for every packet.
        let offset=0;
        while(offset<bytes.length){
          let chunk=entry.chunks[entry.chunks.length-1];
          let used=entry.received%BLOCK_BYTES;
          if(!chunk || used===0){
            chunk=new Uint8Array(Math.min(BLOCK_BYTES,entry.size-entry.received));
            entry.chunks.push(chunk);
            used=0;
          }
          const count=Math.min(bytes.length-offset,chunk.length-used);
          chunk.set(bytes.subarray(offset,offset+count),used);
          offset+=count;
          entry.received+=count;
        }
        job.received+=bytes.length;
        this.watchDownload(job);
      }
      this.progress(job,index);
      return true;
    }
    if(response.error){
      throw new Error(result.error||"Remote file transfer failed");
    }
    if(response.done){
      if(!job.listed||job.entries.some(entry=>entry.received!==entry.size)){
        throw new Error("The remote file transfer ended before all bytes arrived");
      }
      job.finishing=true;
      clearTimeout(job.idleTimer);
      const singleFile=job.entries.length===1 && !job.entries[0].directory && job.entries[0].name===job.name;
      const blob=singleFile ? new Blob(job.entries[0].chunks,{type:"application/octet-stream"}) :
        packageZip(job.entries);
      await this.save(blob,singleFile?job.name:job.name+".zip");
      if(job.cancelled||this.closed||this.jobs.get(job.id)!==job)return true;
      this.retire(job);
      this.emit("job_done",{id:job.id,file_num:result.file_num,speed:0});
      this.message("文件已下载到浏览器");
      return true;
    }
    return false;
  }

  async downloadBlob(blob, name) {
    const href=URL.createObjectURL(blob);
    const anchor=document.createElement("a");
    anchor.href=href;
    anchor.download=name;
    anchor.style.display="none";
    document.body.append(anchor);
    anchor.click();
    anchor.remove();
    setTimeout(()=>URL.revokeObjectURL(href),60000);
  }

  progress(job,fileIndex) {
    this.emit("job_progress",{id:job.id,file_num:fileIndex,
      speed:0,finished_size:job.direction==="upload"?job.sent:job.received});
  }

  cancel(id) {
    const job=this.jobs.get(Number(id));
    if(job){
      job.cancelled=true;
      clearTimeout(job.timer);
      job.waiting?.reject(new Error("File transfer cancelled"));
      this.retire(job);
    }
  }

  fail(job,error) {
    if(job.cancelled || this.closed || this.jobs.get(job.id)!==job)return;
    job.cancelled=true;
    this.retire(job);
    clearTimeout(job.timer);
    job.waiting?.reject(error);
    this.emit("job_error",{id:job.id,file_num:job.fileIndex||0,err:String(error?.message||error)});
    this.message("文件传输失败："+String(error?.message||error));
    try{this.send({file_action:{cancel:{id:job.id}}})}catch{}
  }

  async handleMessage(message) {
    if(message?.file_action?.send_confirm){
      this.confirm(message.file_action.send_confirm);
      return true;
    }
    const response=message?.file_response;
    if(!response)return false;
    const id=response.dir?.id??response.digest?.id??response.block?.id??
      response.done?.id??response.error?.id;
    const job=this.jobs.get(id);
    if(!job)return this.isRetired(id);
    if(job.direction==="upload"&&response.error){
      this.fail(job,new Error(response.error.error||"Remote upload failed"));
      return true;
    }
    try{return await this.receive(message)}
    catch(error){this.fail(job,error);return true}
  }

  close() {
    this.closed=true;
    for(const id of [...this.jobs.keys()])this.cancel(id);
    this.handles.clear();
    this.retiredJobs.clear();
  }
}
