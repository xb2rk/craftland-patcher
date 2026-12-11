"use strict";
let srcMtime=1000, copyMtime=2000, frameCount=3, atlasExists=true;
const A={StatSync:(p)=>p==="/src/a.gif"?{mtimeMs:srcMtime}:(p.endsWith("source.gif")?{mtimeMs:copyMtime}:null), ReaddirSync:(p)=>frameCount===null?null:new Array(frameCount), ExistsSync:(p)=>atlasExists, JoinPath:(...a)=>a.join("/")};
function runGD(d){ const y="/src/a.gif", _="/proj/Cache/Gif/F1/source.gif", k="/proj/Cache/Gif/F1/frames", t={AtlasUUID:"ns.a-xyz"}, h={CurrentProjectFolder:"/proj"}, P=[{delay:100},{delay:100},{delay:100}]; let I; I=P.map((e=>"number"===typeof e.delay?e.delay:100));let __fh=false;try{const __ss=A.StatSync(y),__sc=A.StatSync(_),__fr=A.ReaddirSync(k),__au=(t.AtlasUUID||"").split(".").pop(),__ap=A.JoinPath(h.CurrentProjectFolder,"Cache","Atlas",__au,"merged_image.png");__fh=!!(__ss&&__sc&&__sc.mtimeMs>=__ss.mtimeMs&&__fr&&__fr.length===P.length&&__au&&A.ExistsSync(__ap))}catch(_){}if(d||__fh){ return "cached"; } return "extract"; }
console.log("F1 fresh-copy cached="+(runGD(false)==="cached"));
copyMtime=500; console.log("F2 stale-copy extract="+(runGD(false)==="extract")); copyMtime=2000;
frameCount=2; console.log("F3 count-mismatch extract="+(runGD(false)==="extract")); frameCount=3;
atlasExists=false; console.log("F4 atlas-missing extract="+(runGD(false)==="extract")); atlasExists=true;
copyMtime=500; console.log("F5 caller-flag cached="+(runGD(true)==="cached")); copyMtime=2000;
console.log("HARNESS-F DONE");