const fs = require('node:fs');

function profilerFor(params, getProjectFolder, getRunId, now, log) {
  const config = typeof params?.buildConfig === 'string' ? params.buildConfig : '';
  const eligibleMode = params?.buildSource == null &&
    (params?.type ?? 'FERuntime') === 'FERuntime' &&
    !config.split(' ').includes('release');
  if (!eligibleMode) return undefined;
  try {
    const project = getProjectFolder()?.split(/[\\/]/).filter(Boolean).at(-1)?.toLowerCase();
    if (!['plantsvszombiesfcc', 'digapet'].includes(project)) return undefined;
  } catch {
    return undefined;
  }

  return async function measure(stage, work) {
    const start = now();
    let status = 'returned';
    try {
      return await work();
    } catch (error) {
      status = 'threw';
      throw error;
    } finally {
      try {
        log('Phase310Post ' + JSON.stringify({
          runId: getRunId(), stage, milliseconds: Math.round(now() - start), status,
        }));
      } catch {
        // A diagnostic sink must never affect a build.
      }
    }
  };
}

const replacement = (find, replace) => ({ find, replace, count: 1 });

function runHooks(buildTail, serverArgs, serverTail, clientProject, moduleAccessor) {
  const run = 'Build({...t,phase310RunGame:true})';
  const server = `await this.runServer(${serverArgs})`;
  const clients = `await this.runClients(e),${clientProject}.CurrentProjectType!=M.Offline`;
  return [
    replacement(
      'this.rungame_span=i.StartTransaction("rungame"),this.clientCount=e;',
      'this.rungame_span=i.StartTransaction("rungame"),this.clientCount=e;' +
      `const phase310Measure=(${profilerFor.toString()})(t,()=>${moduleAccessor}.V.Get(h.B)?.CurrentProjectFolder,()=>this.gameRunId,()=>performance.now(),line=>console.userLog(line));` +
      'const phase310RunSpan=phase310Measure??((_stage,work)=>work());',
    ),
    replacement(run + buildTail, 'Build({...t,phase310RunGame:true,phase310Measure})' + buildTail),
    replacement(server + serverTail, `await phase310RunSpan("runServer",()=>this.runServer(${serverArgs}))` + serverTail),
    replacement(clients, clients.replace('await this.runClients(e)', 'await phase310RunSpan("runClients",()=>this.runClients(e))')),
  ];
}

const buildStages = [
  'i.WrapSpan(t,"exportFCG",(()=>_e.Export(e,n,phase310Run&&v&&!n)))',
  'i.WrapSpan(t,"exportMainScene",(()=>ce.Export(e))),se!=c.rW',
  'i.WrapSpan(t,"modExport",(()=>me.Export())),se!=c.rW',
  'i.WrapSpan(t,"exportUI",(()=>pe.Export())),se!=c.rW',
  'i.WrapSpan(t,"locExport",(()=>ue.Export())),se!=c.rW',
  'i.WrapSpan(t,"mergeGamedata",(async()=>{let e=de.DownloadDesc,t=new Map;',
  'i.WrapSpan(t,"finalizeLocData",(async()=>await ue.FinalizeLocData(',
  'i.WrapSpan(t,"finalExport",(async()=>{let e,t;le.ExportChunkData();',
];

const spec = {
  id: 'phase310-postcompile-profile',
  title: 'Local Run Game phase timings for Studio 1.20.4813431',
  risk: 'medium',
  files: [
    {
      path: 'js/common~.070a6b7d.js',
      replacements: [
        ...runHooks(')),u=await c;', 'P.B.CB(d,B)', ',u!=l.rW)throw u;', 's', 'r'),
        replacement(
          'const v="FERuntime"==R,F="unittestBuild"==R,k="release"==R,B="ItemPackage"==R;',
          'const v="FERuntime"==R,F="unittestBuild"==R,k="release"==R,B="ItemPackage"==R;' +
          'const phase310Measure=phase310Run&&v&&!f?e.phase310Measure:void 0;' +
          'const phase310Wrap=(t,name,work)=>phase310Measure' +
          '?i.WrapSpan(t,name,child=>phase310Measure(name,()=>work(child)))' +
          ':i.WrapSpan(t,name,work);',
        ),
        ...buildStages.map(anchor => replacement(anchor, anchor.replace('i.WrapSpan(t,', 'phase310Wrap(t,'))),
        replacement(
          'i.WrapSpan(t,"resourceExport",(t=>de.Export(ee,K,e,t,be))),se!=c.rW',
          'phase310Wrap(t,"resourceExport",(t=>de.Export(ee,K,e,t,be,phase310Measure))),se!=c.rW',
        ),
        replacement(
          'async Export(e,t,i,o,s){this.m_progressCallback=i;',
          'async Export(e,t,i,o,s,phase310Measure){this.m_progressCallback=i;',
        ),
        replacement(
          'async function m(e,t){d.reportProgress(e),await h.WrapSpan(o,e,t),d.buildStep++}',
          'async function m(e,t){d.reportProgress(e),await (phase310Measure' +
          '?h.WrapSpan(o,e,child=>phase310Measure("resource."+e,()=>t(child)))' +
          ':h.WrapSpan(o,e,t)),d.buildStep++}',
        ),
      ],
    },
    { path: 'js/debugView.736d5621.js', replacements: runHooks(')),c=await l;', 'C.B.CB(u,V)', ',c!=s.rW)throw c;', 'o', 'n') },
  ],
};

if (require.main === module) {
  const output = process.argv[2];
  if (!output) throw new Error('usage: node spec.cjs <output.spec.json>');
  fs.writeFileSync(output, JSON.stringify(spec, null, 2) + '\n');
}

module.exports = { profilerFor, spec };
