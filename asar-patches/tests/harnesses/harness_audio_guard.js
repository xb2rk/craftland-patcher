"use strict";
let checkCalls=0, srcMtime=1000, infoMtime=2000, vExists=true, iExists=true;
const _={StatSync:(p)=>{ if(p.endsWith(".info")) return {mtimeMs:infoMtime}; return {mtimeMs:srcMtime}; }, ExistsSync:(p)=>p.endsWith("-webgl.~@FFAUB")?iExists:true};
const u={CheckCacheUpToDate:(e,t)=>{checkCalls++; return false;}};
const E="/proj/Assets/Audio/BGM/M01.ogg", m="/proj/Cache/abc", v="/proj/Cache/abc/M01.~@FFAUB", I="/proj/Cache/abc/M01-webgl.~@FFAUB";
const t={properties:{},version:"1.0.0"}; const b="1.0.0"; const e="x";
function imp(){ let n=null==t.properties||t.version!=b||!_.ExistsSync(v)||!_.ExistsSync(I);let __au=false;try{const __si=_.StatSync(E),__so=_.StatSync(m+".info");__au=!!(__si&&__so&&__si.mtimeMs<=__so.mtimeMs&&_.ExistsSync(v)&&_.ExistsSync(I))}catch(_){}if(!__au&&(n||!u.CheckCacheUpToDate(e,t))){ return "imported"; } return "skipped"; }
checkCalls=0; console.log("A1 unchanged skip="+(imp()==="skipped")+" checkCalls0="+(checkCalls===0));
srcMtime=3000; checkCalls=0; console.log("A2 source-newer imported="+(imp()==="imported")+" checkCalled="+(checkCalls===1)); srcMtime=1000;
iExists=false; checkCalls=0; console.log("A3 webgl-missing imported="+(imp()==="imported")); iExists=true;
infoMtime=500; checkCalls=0; console.log("A4 info-older imported="+(imp()==="imported")); infoMtime=2000;
console.log("HARNESS-AU DONE");