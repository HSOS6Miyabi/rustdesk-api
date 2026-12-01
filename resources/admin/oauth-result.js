"use strict";
(() => {
  let theme="";
  try{theme=localStorage.getItem("rustdesk.console.theme")||"";}catch{}
  document.documentElement.dataset.theme=theme==="dark"||(!theme&&window.matchMedia("(prefers-color-scheme: dark)").matches)?"dark":"light";
  document.getElementById("close-result")?.addEventListener("click",()=>{
    try{window.close();}catch{}
    const hint=document.getElementById("close-hint");
    if(hint)hint.hidden=false;
  });
})();
