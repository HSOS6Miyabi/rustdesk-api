"use strict";
const {test}=require("node:test");
const assert=require("node:assert/strict");
const {File}=require("node:buffer");
const {pathToFileURL}=require("node:url");
const path=require("node:path");

let library;
async function load(){
  library ||= await import(pathToFileURL(path.join(__dirname,"../src/browser_file_transfer.mjs")).href);
  return library;
}
function harness(BrowserFileTransfer){
  const sent=[],events=[],saved=[],notes=[];
  const transfer=new BrowserFileTransfer({
    send:message=>sent.push(message), emit:(type,value)=>events.push([type,value]),
    save:async (blob,name)=>saved.push({blob,name}),
    pendingBytes:()=>0, message:note=>notes.push(note),
    decompress:async data=>data
  });
  return {transfer,sent,events,saved,notes};
}
async function settle(){
  await new Promise(resolve=>setTimeout(resolve,20));
}
test("selected local files create Flutter file-selection events and stream bytes after remote approval",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,sent,events}=harness(BrowserFileTransfer);
  const file=new File(["Hello from browser"],"report.txt",{type:"text/plain",lastModified:1794500000000});
  assert.equal(transfer.register([file]),1);
  const selected=events.find(([name])=>name==="selected_files")[1];
  assert.equal(JSON.parse(selected.file).name,"report.txt");
  assert.equal(JSON.parse(selected.file).entry_type,4);
  transfer.startUpload({id:41,handle_index:Number(selected.handleIndex),to:"C:\\Users\\Meili\\report.txt"});
  assert.equal(sent[0].file_action.receive.files[0].name,"");
  assert.equal(sent[0].file_action.receive.total_size,file.size);
  assert.equal(sent[1].file_response.digest.file_size,file.size);
  assert.equal(sent[1].file_response.digest.is_upload,true);
  transfer.confirm({id:41,file_num:0,offset_blk:0});
  await settle();
  assert.deepEqual(sent.filter(x=>x.file_response?.block).map(x=>x.file_response.block.data.length),[file.size]);
  assert.equal(sent.at(-1).file_response.done.id,41);
  assert.ok(events.some(([name,value])=>name==="job_progress"&&value.finished_size===file.size));
  assert.ok(events.some(([name])=>name==="job_done"));
  assert.equal(transfer.jobs.size,0);
});

test("folder selections preserve relative names and zero-length files are transferred",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,sent,events}=harness(BrowserFileTransfer);
  const folderFiles=[
    Object.assign(new File(["abc"],"hello.txt"),{webkitRelativePath:"photos/2026/hello.txt"}),
    Object.assign(new File([],"empty.dat"),{webkitRelativePath:"photos/empty.dat"})
  ];
  assert.equal(transfer.register(folderFiles,true),1);
  const ev=events[0][1];
  assert.equal(JSON.parse(ev.file).entry_type,0);
  assert.equal(JSON.parse(ev.file).name,"photos");
  transfer.startUpload({id:51,handle_index:Number(ev.handleIndex),to:"D:\\Saved\\photos"});
  assert.deepEqual(sent[0].file_action.receive.files.map(x=>x.name),["2026/hello.txt","empty.dat"]);
  transfer.confirm({id:51,file_num:0,offset_blk:0});
  await settle();
  assert.ok(sent.some(x=>x.file_response?.digest?.file_num===1));
  transfer.confirm({id:51,file_num:1,offset_blk:0});
  await settle();
  assert.ok(sent.some(x=>x.file_response?.block?.file_num===1&&x.file_response.block.data.length===0));
  assert.ok(events.some(([name])=>name==="job_done"));
});

test("remote file download requests and confirms the official RustDesk protocol",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,sent,saved,events}=harness(BrowserFileTransfer);
  transfer.startDownload({id:17,path:"C:\\Users\\Meili\\notes.txt"});
  assert.deepEqual(sent[0].file_action.send,{id:17,path:"C:\\Users\\Meili\\notes.txt",file_num:0,include_hidden:false});
  assert.equal(await transfer.handleMessage({file_response:{dir:{id:17,path:"C:\\Users\\Meili\\notes.txt",
    entries:[{entry_type:4,name:"",size:5,modified_time:100}]}}}),true);
  assert.equal(await transfer.handleMessage({file_response:{digest:{id:17,file_num:0,file_size:5}}}),true);
  assert.equal(sent.at(-1).file_action.send_confirm.offset_blk,0);
  await transfer.handleMessage({file_response:{block:{id:17,file_num:0,data:new TextEncoder().encode("hello"),compressed:false}}});
  await transfer.handleMessage({file_response:{done:{id:17,file_num:0}}});
  assert.equal(saved.length,1);
  assert.equal(saved[0].name,"notes.txt");
  assert.equal(await saved[0].blob.text(),"hello");
  assert.ok(events.some(([name])=>name==="job_done"));
});

test("remote directory is downloaded as a valid zip archive without paths escaping its root",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,saved}=harness(BrowserFileTransfer);
  transfer.startDownload({id:99,path:"/home/remote/Documents"});
  await transfer.handleMessage({file_response:{dir:{id:99,path:"Documents",entries:[
    {name:"report.txt",size:3,entry_type:4},{name:"folder/a.txt",size:2,entry_type:4}
  ]}}});
  await transfer.handleMessage({file_response:{digest:{id:99,file_num:0}}});
  await transfer.handleMessage({file_response:{block:{id:99,file_num:0,data:new TextEncoder().encode("one")}}});
  await transfer.handleMessage({file_response:{digest:{id:99,file_num:1}}});
  await transfer.handleMessage({file_response:{block:{id:99,file_num:1,data:new TextEncoder().encode("ok")}}});
  await transfer.handleMessage({file_response:{done:{id:99,file_num:1}}});
  assert.equal(saved[0].name,"Documents.zip");
  const bytes=new Uint8Array(await saved[0].blob.arrayBuffer());
  const text=new TextDecoder().decode(bytes);
  assert.equal(new DataView(bytes.buffer).getUint32(0,true),0x04034b50);
  assert.ok(text.includes("report.txt"));
  assert.ok(text.includes("folder/a.txt"));
  assert.equal(new DataView(bytes.buffer).getUint32(bytes.length-22,true),0x06054b50);
});

test("invalid directory names, premature transfer completion and oversized transfers fail safely",async()=>{
  const {BrowserFileTransfer,packageZip}=await load();
  assert.throws(()=>packageZip([{name:"../secret.txt",chunks:[]}]),/Invalid file/);
  const {transfer,saved,events}=harness(BrowserFileTransfer);
  transfer.startDownload({id:73,path:"/home/remote/data.bin"});
  await transfer.handleMessage({file_response:{dir:{id:73,path:"data.bin",entries:[{name:"",size:500,entry_type:4}]}}});
  await transfer.handleMessage({file_response:{done:{id:73,file_num:0}}});
  assert.equal(saved.length,0);
  assert.ok(events.some(([name])=>name==="job_error"));
  assert.equal(transfer.jobs.size,0);
  transfer.close();
  assert.throws(()=>transfer.startDownload({id:74,path:"file.txt"}),/unavailable/);
});

test("remote upload errors close outstanding confirmation tasks without uploading data",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,sent,events}=harness(BrowserFileTransfer);
  transfer.register([new File(["abc"],"name.txt")]);
  transfer.startUpload({id:91,handle_index:1,to:"C:\\name.txt"});
  await transfer.handleMessage({file_response:{error:{id:91,file_num:0,error:"Permission denied"}}});
  await settle();
  assert.ok(events.some(([name,value])=>name==="job_error"&&value.err==="Permission denied"));
  assert.equal(sent.filter(x=>x.file_response?.block).length,0);
});


test("upload failure cancels pending work and does not affect a reused transfer ID",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,sent,events}=harness(BrowserFileTransfer);
  transfer.pendingBytes=()=>1024*1024;
  transfer.register([new File([new Uint8Array(65536)],"first.bin")]);
  transfer.startUpload({id:9,handle_index:1,to:"first.bin"});
  transfer.confirm({id:9,file_num:0,offset_blk:0});
  await settle();
  await transfer.handleMessage({file_response:{error:{id:9,file_num:0,error:"Stopped"}}});
  transfer.pendingBytes=()=>0;
  transfer.startDownload({id:9,path:"second.bin"});
  await settle();
  assert.equal(sent.filter(x=>x.file_response?.block).length,0);
  assert.equal(sent.filter(x=>x.file_response?.done).length,0);
  assert.equal(transfer.jobs.get(9).direction,"download");
  assert.equal(events.filter(([name])=>name==="job_error").length,1);
  transfer.close();
});

test("failed transfer initiation leaves no job and retains an upload selection",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer}=harness(BrowserFileTransfer);
  transfer.register([new File(["hello"],"file.txt")]);
  transfer.send=()=>{throw Error("connection lost")};
  assert.throws(()=>transfer.startUpload({id:1,handle_index:1,to:"file.txt"}),/connection lost/);
  assert.equal(transfer.jobs.size,0);
  assert.equal(transfer.handles.size,1);
  assert.throws(()=>transfer.startDownload({id:1,path:"file.txt"}),/connection lost/);
  assert.equal(transfer.jobs.size,0);
});

test("file resume offsets and single-entry directory archives preserve the correct bytes and names",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,sent,events,saved}=harness(BrowserFileTransfer);
  const size=65537;
  transfer.register([new File([new Uint8Array(size)],"resume.bin")]);
  transfer.startUpload({id:1,handle_index:1,to:"resume.bin"});
  transfer.confirm({id:1,file_num:0,offset_blk:1});
  await settle();
  const blocks=sent.filter(x=>x.file_response?.block).map(x=>x.file_response.block);
  assert.equal(blocks.length,1);
  assert.equal(blocks[0].blk_id,1);
  assert.equal(blocks[0].data.length,1);
  assert.ok(events.some(([name,value])=>name==="job_progress"&&value.finished_size===size));
  transfer.startDownload({id:2,path:"/remote/Documents"});
  await transfer.handleMessage({file_response:{dir:{id:2,entries:[{name:"one.txt",entry_type:4,size:1}]}}});
  await transfer.handleMessage({file_response:{block:{id:2,file_num:0,data:Uint8Array.of(7)}}});
  await transfer.handleMessage({file_response:{done:{id:2,file_num:0}}});
  assert.equal(saved[0].name,"Documents.zip");
  assert.equal(saved[0].blob.type,"application/zip");
});

test("downloads reject incomplete metadata, repeated listings and oversized payloads immediately",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,saved,events}=harness(BrowserFileTransfer);
  transfer.startDownload({id:1,path:"data.bin"});
  await transfer.handleMessage({file_response:{done:{id:1,file_num:0}}});
  transfer.startDownload({id:2,path:"data.bin"});
  await transfer.handleMessage({file_response:{dir:{id:2,entries:[{name:"",size:1,entry_type:4}]}}});
  await transfer.handleMessage({file_response:{block:{id:2,file_num:0,data:Uint8Array.of(1,2)}}});
  transfer.startDownload({id:3,path:"data.bin"});
  const directory={file_response:{dir:{id:3,entries:[{name:"",size:1,entry_type:4}]}}};
  await transfer.handleMessage(directory);
  await transfer.handleMessage(directory);
  assert.equal(saved.length,0);
  assert.equal(transfer.jobs.size,0);
  assert.equal(events.filter(([name])=>name==="job_error").length,3);
});


test("stalled downloads release their job and ignore late completion",async()=>{
  const {BrowserFileTransfer}=await load();
  const sent=[],events=[],saved=[];
  const transfer=new BrowserFileTransfer({
    send:msg=>sent.push(msg),emit:(name,value)=>events.push([name,value]),
    save:async blob=>saved.push(blob),idleTimeoutMs:25
  });
  transfer.startDownload({id:1,path:"stalled.bin"});
  await new Promise(resolve=>setTimeout(resolve,90));
  assert.equal(transfer.jobs.size,0);
  assert.ok(events.some(([name,value])=>name==="job_error"&&/timed out/.test(value.err)));
  assert.ok(sent.some(msg=>msg.file_action?.cancel?.id===1));
  assert.equal(await transfer.handleMessage({file_response:{done:{id:1,file_num:0}}}),true);
  assert.equal(saved.length,0);
  transfer.close();
});

test("a congested upload times out without retaining its transfer slot",async()=>{
  const {BrowserFileTransfer}=await load();
  const sent=[],events=[];
  const transfer=new BrowserFileTransfer({send:msg=>sent.push(msg),
    emit:(name,value)=>events.push([name,value]),pendingBytes:()=>1024*1024,idleTimeoutMs:25});
  transfer.register([new File(["data"],"blocked.bin")]);
  transfer.startUpload({id:2,handle_index:1,to:"blocked.bin"});
  transfer.confirm({id:2,file_num:0,offset_blk:0});
  await new Promise(resolve=>setTimeout(resolve,120));
  assert.equal(transfer.jobs.size,0);
  assert.ok(events.some(([name,value])=>name==="job_error"&&/stalled/.test(value.err)));
  assert.equal(sent.filter(msg=>msg.file_response?.block).length,0);
  transfer.close();
});

test("concurrent downloads share the browser byte limit",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,events}=harness(BrowserFileTransfer);
  const list=id=>({file_response:{dir:{id,entries:[{name:"",entry_type:4,size:300*1024*1024}]}}});
  transfer.startDownload({id:1,path:"first.bin"});
  transfer.startDownload({id:2,path:"second.bin"});
  await transfer.handleMessage(list(1));
  await transfer.handleMessage(list(2));
  assert.equal(transfer.jobs.has(1),true);
  assert.equal(transfer.jobs.has(2),false);
  assert.ok(events.some(([name,value])=>name==="job_error"&&value.id===2));
  transfer.cancel(1);
  transfer.startDownload({id:3,path:"third.bin"});
  await transfer.handleMessage(list(3));
  assert.equal(transfer.jobs.has(3),true);
  transfer.close();
});

test("small download blocks are packed into chunks without changing file bytes",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,saved}=harness(BrowserFileTransfer);
  transfer.startDownload({id:4,path:"packet.bin"});
  const size=65539;
  await transfer.handleMessage({file_response:{dir:{id:4,entries:[{name:"",entry_type:4,size}]}}});
  const expected=Uint8Array.from({length:size},(_,i)=>i%251);
  for(let i=0;i<size;i+=997){
    await transfer.handleMessage({file_response:{block:{id:4,file_num:0,data:expected.subarray(i,i+997)}}});
  }
  assert.equal(transfer.jobs.get(4).entries[0].chunks.length,2);
  await transfer.handleMessage({file_response:{done:{id:4,file_num:0}}});
  assert.deepEqual(new Uint8Array(await saved[0].blob.arrayBuffer()),expected);
  transfer.close();
});

test("same-named local files remain independent upload selections",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,events,sent}=harness(BrowserFileTransfer);
  assert.equal(transfer.register([new File(["a"],"report.txt"),new File(["bc"],"report.txt")]),2);
  const selections=events.filter(([name])=>name==="selected_files").map(([,value])=>value);
  assert.equal(selections.length,2);
  assert.notEqual(selections[0].handleIndex,selections[1].handleIndex);
  assert.deepEqual(selections.map(item=>JSON.parse(item.file).size),[1,2]);
  transfer.startUpload({id:11,handle_index:Number(selections[0].handleIndex),to:"report.txt"});
  transfer.confirm({id:11,file_num:0,offset_blk:0});
  await settle();
  assert.equal(sent[0].file_action.receive.files.length,1);
  assert.equal(transfer.handles.size,1);
  transfer.close();
});

test("invalid folder selections do not alter pending file handles",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,events}=harness(BrowserFileTransfer);
  const files=["a","b"].map(text=>Object.assign(new File([text],"same.txt"),{webkitRelativePath:"folder/same.txt"}));
  assert.throws(()=>transfer.register(files,true),/Duplicate selected file path/);
  assert.equal(transfer.handles.size,0);
  assert.equal(events.length,0);
  transfer.close();
});

test("transport rejection releases file jobs and keeps unstarted selections",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,events}=harness(BrowserFileTransfer);
  transfer.register([new File(["data"],"file.txt")]);
  transfer.send=()=>false;
  assert.throws(()=>transfer.startUpload({id:1,handle_index:1,to:"file.txt"}),/could not be sent/);
  assert.equal(transfer.handles.size,1);
  assert.throws(()=>transfer.startDownload({id:2,path:"file.txt"}),/could not be sent/);
  assert.equal(transfer.jobs.size,0);
  transfer.send=message=>!message.file_response?.digest;
  transfer.startUpload({id:3,handle_index:1,to:"file.txt"});
  await settle();
  assert.equal(transfer.jobs.size,0);
  assert.equal(events.filter(([name])=>name==="job_done").length,0);
  assert.ok(events.some(([name,value])=>name==="job_error"&&/could not be sent/.test(value.err)));
  transfer.close();
});

test("a short local file read cannot complete an upload",async()=>{
  const {BrowserFileTransfer}=await load();
  const {transfer,events,sent}=harness(BrowserFileTransfer);
  const short={name:"file.txt",size:5,lastModified:0,slice(){return new Blob(["abc"])}};
  transfer.register([short]);
  transfer.startUpload({id:1,handle_index:1,to:"file.txt"});
  transfer.confirm({id:1,file_num:0,offset_blk:0});
  await settle();
  assert.equal(transfer.jobs.size,0);
  assert.equal(sent.some(item=>item.file_response?.done),false);
  assert.ok(events.some(([name,value])=>name==="job_error"&&/read completely/.test(value.err)));
  transfer.close();
});
