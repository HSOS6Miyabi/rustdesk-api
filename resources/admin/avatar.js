"use strict";
(function(root){
  const SIZE=256, QUALITY=0.78, MAX_FILE=20*1024*1024, MAX_PIXELS=24_000_000;
  const linear=Float64Array.from({length:256},(_,i)=>{
    const v=i/255;return v<=0.04045?v/12.92:((v+0.055)/1.055)**2.4;
  });
  const srgb=v=>Math.round(255*(v<=0.0031308?12.92*v:1.055*Math.max(0,v)**(1/2.4)-0.055));
  const clamp=(v,min,max)=>Math.min(max,Math.max(min,v));

  function safeURL(value){
    const text=String(value||"").trim();
    if(/^\/avatar\/[1-9][0-9]{0,19}\/[a-f0-9]{48}\.webp$/.test(text))return text;
    if(!/^https:\/\//.test(text)||text.length>2048||/[\s\\]/.test(text))return "";
    try{
      const url=new URL(text);
      return url.protocol==="https:"&&url.hostname&&!url.username&&!url.password?url.href:"";
    }catch{return "";}
  }

  // Exact box integration in linear light. Premultiplied alpha prevents
  // transparent edge pixels from creating colored halos during downsampling.
  // Every source pixel contributes according to the area covered by the output.
  function areaResize(source, width, height, outWidth, outHeight){
    if(![width,height,outWidth,outHeight].every(Number.isSafeInteger)||
      Math.min(width,height,outWidth,outHeight)<1||outWidth>width||outHeight>height||
      source.length!==width*height*4||width*height>MAX_PIXELS)throw Error("无效的图像尺寸");
    if(width===outWidth&&height===outHeight)return new Uint8ClampedArray(source);
    const result=new Uint8ClampedArray(outWidth*outHeight*4);
    const sx=width/outWidth,sy=height/outHeight,area=sx*sy;
    for(let y=0;y<outHeight;y++){
      const y0=y*sy,y1=Math.min(height,(y+1)*sy);
      for(let x=0;x<outWidth;x++){
        const x0=x*sx,x1=Math.min(width,(x+1)*sx);
        let a=0,r=0,g=0,b=0;
        for(let iy=Math.floor(y0);iy<Math.ceil(y1);iy++){
          const wy=Math.min(y1,iy+1)-Math.max(y0,iy);
          for(let ix=Math.floor(x0);ix<Math.ceil(x1);ix++){
            const weight=wy*(Math.min(x1,ix+1)-Math.max(x0,ix));
            const pos=(iy*width+ix)*4,alpha=source[pos+3]/255*weight;
            a+=alpha;
            r+=linear[source[pos]]*alpha;
            g+=linear[source[pos+1]]*alpha;
            b+=linear[source[pos+2]]*alpha;
          }
        }
        const p=(y*outWidth+x)*4;
        if(a>0){result[p]=srgb(r/a);result[p+1]=srgb(g/a);result[p+2]=srgb(b/a);}
        result[p+3]=Math.round(255*a/area);
      }
    }
    return result;
  }

  function cropRect(width,height,zoom,cx,cy){
    const shortest=Math.min(width,height);
    const maximum=Math.max(1,shortest/SIZE);
    const z=clamp(Number(zoom)||1,1,maximum);
    const size=Math.max(1,Math.min(shortest,Math.round(shortest/z)));
    return {size,x:clamp(Math.round(cx-size/2),0,width-size),y:clamp(Math.round(cy-size/2),0,height-size)};
  }

  async function decodeFile(file){
    if(!file||file.size<1||file.size>MAX_FILE)throw Error("请选择不超过 20 MiB 的图片");
    const type=String(file.type||"").toLowerCase();
    if(!/^(image\/(jpeg|png|webp|avif|heic|heif|bmp|x-ms-bmp|gif))$/.test(type)&&
       (type||!/\.(jpe?g|png|webp|avif|hei[cf]|bmp|gif)$/i.test(file.name||"")))
      throw Error("请选择 JPEG、PNG、WebP、AVIF、HEIC、BMP 或 GIF 图片");
    let bitmap;
    if(typeof createImageBitmap==="function"){
      try{bitmap=await createImageBitmap(file,{imageOrientation:"from-image"});}catch{}
    }
    if(!bitmap){
      const url=URL.createObjectURL(file);
      try{
        const img=new Image();img.src=url;
        await img.decode();
        if(img.naturalWidth*img.naturalHeight>MAX_PIXELS)throw Error("图片像素总数不能超过 2400 万");
        const canvas=document.createElement("canvas");
        canvas.width=img.naturalWidth;canvas.height=img.naturalHeight;
        canvas.getContext("2d").drawImage(img,0,0);
        bitmap=canvas;
      }catch(err){throw Error(err.message==="图片像素总数不能超过 2400 万"?err.message:"当前浏览器无法解码这张图片，请选择其他格式");}
      finally{URL.revokeObjectURL(url);}
    }
    if(!bitmap.width||!bitmap.height||bitmap.width*bitmap.height>MAX_PIXELS){
      disposeImage(bitmap);throw Error("图片像素总数不能超过 2400 万");
    }
    return bitmap;
  }
  function disposeImage(source){
    if(!source)return;
    if(typeof source.close==="function")source.close();
    else{source.width=0;source.height=0;}
  }

  // Canvas is rendered in sRGB. Some browsers attach a color profile or
  // other metadata to the encoded image; keep only the static image chunks.
  async function normalizeCanvasWebP(blob){
    const bytes=new Uint8Array(await blob.arrayBuffer());
    const input=new DataView(bytes.buffer);
    const fourCC=offset=>String.fromCharCode(...bytes.subarray(offset,offset+4));
    if(bytes.length<20||fourCC(0)!=="RIFF"||fourCC(8)!=="WEBP"||input.getUint32(4,true)+8!==bytes.length)
      throw Error("无法生成有效的 WebP 头像");
    const output=new Uint8Array(bytes.length);
    output.set(bytes.subarray(0,12));
    let written=12,hasImage=false;
    for(let offset=12;offset<bytes.length;){
      if(bytes.length-offset<8)throw Error("无法生成有效的 WebP 头像");
      const type=fourCC(offset),size=input.getUint32(offset+4,true),end=offset+8+size,next=end+(size&1);
      if(next>bytes.length)throw Error("无法生成有效的 WebP 头像");
      if(!["ICCP","EXIF","XMP "].includes(type)){
        if(!["VP8X","ALPH","VP8 ","VP8L"].includes(type))throw Error("无法生成静态 WebP 头像");
        output.set(bytes.subarray(offset,end),written);
        if(type==="VP8X"){
          if(size!==10)throw Error("无法生成有效的 WebP 头像");
          output[written+8]&=~0x2c;
        }
        if(type==="VP8 "||type==="VP8L")hasImage=true;
        written+=next-offset;
      }
      offset=next;
    }
    if(!hasImage)throw Error("无法生成有效的 WebP 头像");
    new DataView(output.buffer).setUint32(4,written-8,true);
    return new Blob([output.subarray(0,written)],{type:"image/webp"});
  }

  async function encodeCrop(source,rect){
    const output=document.createElement("canvas");
    output.width=SIZE;output.height=SIZE;
    const ctx=output.getContext("2d");
    if(rect.size>SIZE){
      const crop=document.createElement("canvas");
      crop.width=rect.size;crop.height=rect.size;
      try{
        const c=crop.getContext("2d",{willReadFrequently:true});
        c.drawImage(source,rect.x,rect.y,rect.size,rect.size,0,0,rect.size,rect.size);
        const pixels=c.getImageData(0,0,rect.size,rect.size).data;
        const result=ctx.createImageData(SIZE,SIZE);
        result.data.set(areaResize(pixels,rect.size,rect.size,SIZE,SIZE));
        ctx.putImageData(result,0,0);
      }finally{crop.width=0;crop.height=0;}
    }else{
      ctx.imageSmoothingEnabled=true;ctx.imageSmoothingQuality="high";
      ctx.drawImage(source,rect.x,rect.y,rect.size,rect.size,0,0,SIZE,SIZE);
    }
    try{
      const blob=await new Promise(resolve=>output.toBlob(resolve,"image/webp",QUALITY));
      if(!blob||blob.type!=="image/webp")throw Error("当前浏览器不支持 WebP 编码，请使用支持 WebP 的浏览器");
      const normalized=await normalizeCanvasWebP(blob);
      if(normalized.size>256*1024)throw Error("编码后的头像超过 256 KiB");
      return normalized;
    }finally{output.width=0;output.height=0;}
  }

  function openEditor({save,closed}){
    const dialog=document.createElement("dialog");
    dialog.className="avatar-editor";dialog.setAttribute("aria-labelledby","avatar-editor-title");
    dialog.innerHTML='<header class="avatar-editor-header"><div><h2 id="avatar-editor-title">修改头像</h2><p>选择图片并裁剪。原始图片仅在当前浏览器中处理。</p></div><button type="button" class="btn btn-sm" data-avatar-close aria-label="关闭头像编辑器">关闭</button></header>'+
      '<div class="avatar-editor-body"><div class="field"><label for="avatar-source-file">选择图片</label><input id="avatar-source-file" type="file" accept="image/jpeg,image/png,image/webp,image/avif,image/heic,image/heif,image/bmp,image/gif,.avif,.heic,.heif"></div>'+
      '<div class="avatar-crop-preview"><canvas width="256" height="256" aria-label="圆形头像裁剪预览" hidden></canvas><span class="avatar-crop-empty">请选择图片</span></div>'+
      '<div class="avatar-crop-controls"><label>缩放<input data-avatar-zoom type="range" min="1" max="1" step="0.01" value="1" disabled></label>'+
      '<label>水平位置<input data-avatar-x type="range" min="0" max="1000" step="1" value="500" disabled></label>'+
      '<label>垂直位置<input data-avatar-y type="range" min="0" max="1000" step="1" value="500" disabled></label></div>'+
      '<p class="avatar-crop-hint">拖动预览可调整取景位置，滚动鼠标滚轮或双指捏合可缩放，也可使用滑块精确调整。保存为 256 × 256 WebP 图片。</p>'+
      '<p class="avatar-crop-error" role="alert" aria-live="polite" hidden></p></div>'+
      '<footer class="avatar-editor-footer"><button type="button" class="btn" data-avatar-close>取消</button><button type="button" class="btn btn-primary" data-avatar-save disabled>保存头像</button></footer>';
    document.body.append(dialog);
    const file=dialog.querySelector("#avatar-source-file"),canvas=dialog.querySelector("canvas"),
      empty=dialog.querySelector(".avatar-crop-empty"),zoom=dialog.querySelector("[data-avatar-zoom]"),
      horizontal=dialog.querySelector("[data-avatar-x]"),vertical=dialog.querySelector("[data-avatar-y]"),
      button=dialog.querySelector("[data-avatar-save]"),error=dialog.querySelector(".avatar-crop-error"),
      closeButtons=[...dialog.querySelectorAll("[data-avatar-close]")];
    let source=null,cx=0,cy=0,rect=null,serial=0,busy=false,loading=false,ended=false,gesture=null;
    const pointers=new Map();
    function showError(message){error.textContent=message||"";error.hidden=!message;}
    function sync(){
      file.disabled=busy;
      button.disabled=busy||loading||!source;
      button.textContent=busy?"正在保存…":"保存头像";
      zoom.disabled=busy||loading||!source||Number(zoom.max)<=1;
      horizontal.disabled=busy||loading||!rect||source.width===rect.size;
      vertical.disabled=busy||loading||!rect||source.height===rect.size;
      for(const item of closeButtons)item.disabled=busy;
    }
    function preview(){
      if(!source){canvas.hidden=true;empty.hidden=false;rect=null;sync();return;}
      rect=cropRect(source.width,source.height,zoom.value,cx,cy);
      cx=rect.x+rect.size/2;cy=rect.y+rect.size/2;
      horizontal.value=source.width===rect.size?500:Math.round(1000*rect.x/(source.width-rect.size));
      vertical.value=source.height===rect.size?500:Math.round(1000*rect.y/(source.height-rect.size));
      const ctx=canvas.getContext("2d");
      ctx.clearRect(0,0,SIZE,SIZE);ctx.imageSmoothingEnabled=true;ctx.imageSmoothingQuality="high";
      ctx.drawImage(source,rect.x,rect.y,rect.size,rect.size,0,0,SIZE,SIZE);
      canvas.hidden=false;empty.hidden=true;sync();
    }
    function finish(force=false){
      if(ended||busy&&!force)return;
      ended=true;serial++;disposeImage(source);source=null;pointers.clear();gesture=null;
      dialog.close();dialog.remove();closed?.();
    }
    for(const item of closeButtons)item.addEventListener("click",()=>finish());
    dialog.addEventListener("cancel",event=>{event.preventDefault();finish();});
    file.addEventListener("change",async()=>{
      if(!file.files?.[0]||busy)return;
      const generation=++serial;loading=true;showError("");
      disposeImage(source);source=null;pointers.clear();gesture=null;preview();
      try{
        const decoded=await decodeFile(file.files[0]);
        if(ended||generation!==serial){disposeImage(decoded);return;}
        source=decoded;cx=source.width/2;cy=source.height/2;
        zoom.value="1";zoom.max=String(Math.max(1,Math.min(source.width,source.height)/SIZE));
      }catch(err){if(!ended&&generation===serial)showError(err.message||"无法读取图片");}
      finally{if(!ended&&generation===serial){loading=false;preview();}}
    });
    zoom.addEventListener("input",preview);
    horizontal.addEventListener("input",()=>{if(source&&rect){cx=Number(horizontal.value)/1000*(source.width-rect.size)+rect.size/2;preview();}});
    vertical.addEventListener("input",()=>{if(source&&rect){cy=Number(vertical.value)/1000*(source.height-rect.size)+rect.size/2;preview();}});
    function pointerGeometry(){
      const [a,b]=pointers.values();
      if(!a)return null;
      return b?{x:(a.x+b.x)/2,y:(a.y+b.y)/2,distance:Math.hypot(a.x-b.x,a.y-b.y)}:{...a,distance:0};
    }
    function startGesture(){
      const point=pointerGeometry();
      gesture=point&&rect?{point,zoom:Number(zoom.value),rect:{...rect}}:null;
    }
    function transformCrop(original,requestedZoom,from,to){
      const bounds=canvas.getBoundingClientRect();
      if(!bounds.width||!bounds.height)return;
      zoom.value=String(clamp(requestedZoom,1,Number(zoom.max)));
      const size=cropRect(source.width,source.height,zoom.value,cx,cy).size;
      const sourceX=original.x+(from.x-bounds.left)*original.size/bounds.width;
      const sourceY=original.y+(from.y-bounds.top)*original.size/bounds.height;
      cx=sourceX-((to.x-bounds.left)/bounds.width-0.5)*size;
      cy=sourceY-((to.y-bounds.top)/bounds.height-0.5)*size;
      preview();
    }
    canvas.addEventListener("wheel",event=>{
      if(!source||busy||loading||!rect)return;
      event.preventDefault();
      const delta=event.deltaY*(event.deltaMode===1?16:event.deltaMode===2?canvas.clientHeight:1);
      const point={x:event.clientX,y:event.clientY};
      transformCrop(rect,Number(zoom.value)*Math.exp(-delta/500),point,point);
      startGesture();
    },{passive:false});
    canvas.addEventListener("pointerdown",event=>{
      if(!source||busy||loading||event.button!==0||pointers.size>=2)return;
      pointers.set(event.pointerId,{x:event.clientX,y:event.clientY});
      canvas.setPointerCapture(event.pointerId);event.preventDefault();
      startGesture();
    });
    canvas.addEventListener("pointermove",event=>{
      if(!gesture||!pointers.has(event.pointerId)||busy||loading)return;
      pointers.set(event.pointerId,{x:event.clientX,y:event.clientY});
      const point=pointerGeometry();
      const scale=gesture.point.distance>0?point.distance/gesture.point.distance:1;
      transformCrop(gesture.rect,gesture.zoom*scale,gesture.point,point);
    });
    for(const type of ["pointerup","pointercancel","lostpointercapture"])
      canvas.addEventListener(type,event=>{if(pointers.delete(event.pointerId))startGesture();});
    button.addEventListener("click",async()=>{
      if(busy||loading||!source||!rect)return;
      busy=true;showError("");sync();
      try{
        // Yield once so the disabled controls and progress text are painted.
        await new Promise(resolve=>requestAnimationFrame(()=>resolve()));
        if(ended)return;
        const blob=await encodeCrop(source,{...rect});
        if(ended)return;
        await save(blob);
        finish(true);
      }catch(err){if(!ended){showError(err.message||"无法保存头像");busy=false;sync();}}
    });
    dialog.showModal();file.focus();sync();
    return {close:()=>finish(true)};
  }

  function initial(name){return Array.from(String(name||"").trim())[0]?.toUpperCase()||"U";}
  function applyImage(node,value){
    const url=safeURL(value),old=node.querySelector("img[data-user-avatar]");
    if(old&&old.getAttribute("src")===url)return;
    old?.remove();
    node.classList.remove("avatar-loaded");
    if(!url)return;
    const img=document.createElement("img");
    img.alt="";img.loading="lazy";img.decoding="async";img.referrerPolicy="no-referrer";
    img.setAttribute("data-user-avatar","");
    img.src=url;node.append(img);
  }

  // One bounded lookup per group of visible references, rather than a request
  // for every account or a download of the entire directory.
  function directory(lookup){
    let session="",generation=0;
    const cache=new Map(),pending=new Set();
    function clear(){generation++;cache.clear();pending.clear();}
    function useSession(token){if(token!==session){session=token;clear();}}
    function hydrate(scope,token){
      useSession(token);
      if(!scope?.querySelectorAll||!token)return;
      const nodes=[...scope.querySelectorAll("[data-avatar-ref]")],missing=new Set();
      const now=Date.now();
      for(const node of nodes){
        const ref=node.dataset.avatarRef;
        if(!ref||node.dataset.avatarKnown==="1")continue;
        const found=cache.get(ref);
        if(found&&found.until>now){applyImage(node,found.url);continue;}
        if(!pending.has(ref))missing.add(ref);
      }
      const keys=[...missing],epoch=generation;
      for(let i=0;i<keys.length;i+=200){
        const group=keys.slice(i,i+200);
        group.forEach(key=>pending.add(key));
        const ids=[],usernames=[];
        for(const key of group){
          if(key.startsWith("id:")){const id=Number(key.slice(3));if(Number.isSafeInteger(id)&&id>0)ids.push(id);}
          else if(key.startsWith("name:"))usernames.push(key.slice(5));
        }
        Promise.resolve().then(()=>lookup({ids,usernames})).then(result=>{
          if(generation!==epoch)return;
          const until=Date.now()+30000;
          for(const key of group)cache.set(key,{url:"",until});
          for(const row of result?.list||[]){
            const entry={url:safeURL(row.avatar),until};
            if(row.id)cache.set("id:"+row.id,entry);
            if(row.username)cache.set("name:"+row.username,entry);
          }
          // Re-rendering the parent page while the request was in progress
          // replaces the nodes. Apply results to the currently attached ones.
          for(const node of document.querySelectorAll("[data-avatar-ref]")){
            if(node.dataset.avatarKnown==="1")continue;
            const entry=cache.get(node.dataset.avatarRef);
            if(entry&&entry.until>Date.now())applyImage(node,entry.url);
          }
        }).catch(()=>{
          if(generation===epoch)for(const key of group)cache.set(key,{url:"",until:Date.now()+3000});
        }).finally(()=>{if(generation===epoch)for(const key of group)pending.delete(key);});
      }
      if(cache.size>2000)for(const [key,value] of cache){if(value.until<=now||cache.size>2000)cache.delete(key);}
    }
    return {hydrate,clear};
  }

  if(typeof document!=="undefined"){
    document.addEventListener("load",event=>{
      const image=event.target;
      if(image?.matches?.("img[data-user-avatar]"))image.parentElement?.classList.add("avatar-loaded");
    },true);
    document.addEventListener("error",event=>{
      const image=event.target;
      if(image?.matches?.("img[data-user-avatar]")){
        image.parentElement?.classList.remove("avatar-loaded");
        image.remove();
      }
    },true);
  }

  const api={SIZE,QUALITY,safeURL,initial,areaResize,cropRect,normalizeCanvasWebP,encodeCrop,openEditor,directory,applyImage};
  if(typeof module!=="undefined"&&module.exports)module.exports=api;
  else root.RustDeskAvatar=api;
})(typeof window!=="undefined"?window:globalThis);
