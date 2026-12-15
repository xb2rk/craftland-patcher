// Convert the JS oracle's lexer ATN to a reconstructed FCGLexer.g4.
// Per mode: rules reachable from mode start state; per rule: NFA
// state-elimination to regex. Lexer actions (channel/mode) are
// collected from ActionTransitions via atn.lexerActions.
const fs = require('fs');
const patchedPath = process.env.ORACLE_PATCHED_JS || 'C:/Users/N0BODY/AppData/Local/Temp/cc12-antlr-oracle/server_syntax.patched.js';
const mods = require(patchedPath);
const { FCGLexer } = mods.lexer;
const atn = FCGLexer._ATN;
const vocab = FCGLexer.VOCABULARY;

function escChar(cp) {
  if (cp === 0x0A) return '\\n';
  if (cp === 0x0D) return '\\r';
  if (cp === 0x09) return '\\t';
  if (cp === 0x5C) return '\\\\';
  if (cp === 0x27) return "\\'";
  if (cp === 0x22) return '\\"';
  if (cp < 0x20 || cp > 0x7E) return '\\u' + cp.toString(16).toUpperCase().padStart(4, '0');
  return String.fromCharCode(cp);
}
const charLit = cp => `'${escChar(cp)}'`;
function setLit(intervals) {
  if (intervals.length === 1 && intervals[0].a === intervals[0].b) return charLit(intervals[0].a);
  return '[' + intervals.map(iv => iv.a === iv.b ? escChar(iv.a) : `${escChar(iv.a)}-${escChar(iv.b)}`).join('') + ']';
}

function ruleGraph(ruleIndex) {
  const start = atn.ruleToStartState[ruleIndex].stateNumber;
  const stop = atn.ruleToStopState[ruleIndex].stateNumber;
  const edges = new Map();
  const add = (from, to, label) => {
    if (!edges.has(from)) edges.set(from, []);
    edges.get(from).push({ to, label });
  };
  const visited = new Set();
  const stack = [start];
  const actions = new Set();
  while (stack.length) {
    const sn = stack.pop();
    if (visited.has(sn)) continue;
    visited.add(sn);
    const st = atn.states[sn];
    for (const tr of st.transitions || []) {
      const tn = tr.target.stateNumber;
      const cn = tr.constructor.name;
      if (cn === 'AtomTransition') add(sn, tn, charLit(tr._label));
      else if (cn === 'RangeTransition') add(sn, tn, tr._label !== undefined ? charLit(tr._label) : setLit([{ a: tr.from, b: tr.to }]));
      else if (cn === 'SetTransition') add(sn, tn, setLit(tr.set._intervals || tr.set.intervals));
      else if (cn === 'NotSetTransition') add(sn, tn, '~' + setLit(tr.set._intervals || tr.set.intervals));
      else if (cn === 'WildcardTransition') add(sn, tn, '.');
      else if (cn === 'ActionTransition') { actions.add(tr.actionIndex); add(sn, tn, ''); }
      else if (cn === 'RuleTransition') {
        // JS ATN: target = callee start; real continuation is followState.
        const calleeStart = atn.ruleToStartState[tr.ruleIndex].stateNumber;
        const calleeStop = atn.ruleToStopState[tr.ruleIndex].stateNumber;
        const cont = tr.followState ? tr.followState.stateNumber : tn;
        add(sn, calleeStart, '');
        add(calleeStop, cont, '');
        if (!visited.has(calleeStart)) stack.push(calleeStart);
        if (!visited.has(cont)) stack.push(cont);
        continue;
      } else add(sn, tn, '');
      const tst = atn.states[tn];
      if (tst.constructor.name === 'RuleStopState' && tst.ruleIndex !== ruleIndex) continue;
      if (!visited.has(tn)) stack.push(tn);
    }
  }
  return { edges, start, stop, actions: [...actions] };
}

// Regex AST. EPS is a real epsilon edge (matches empty string);
// null means "no edge". EMPTY below is only the identity element
// returned for a missing result, never stored on an edge.
const EPS = { t: 'eps' };
const lit = s => ({ t: 'lit', s });
const isEmptyRe = r => !r || r.t === 'eps';
function concat(a, b) {
  if (isEmptyRe(a)) return b || EPS;
  if (isEmptyRe(b)) return a;
  return { t: 'concat', parts: [...(a.t === 'concat' ? a.parts : [a]), ...(b.t === 'concat' ? b.parts : [b])] };
}
function alt(a, b) {
  const parts = [];
  for (const x of [a, b]) {
    if (!x) continue;
    if (x.t === 'alt') parts.push(...x.parts); else parts.push(x);
  }
  if (!parts.length) return null;
  if (parts.length === 1) return parts[0];
  return { t: 'alt', parts };
}
const star = a => (!a || a.t === 'eps') ? EPS : { t: 'star', sub: a };

function render(n, ctx) {
  if (!n) return '';
  switch (n.t) {
    case 'eps': return '';
    case 'lit': return n.s;
    case 'concat': {
      const s = n.parts.map(p => render(p, 'concat')).filter(s => s !== '').join(' ');
      return ctx === 'rep' && s !== '' ? `(${s})` : s;
    }
    case 'alt': {
      const s = n.parts.map(p => render(p, 'alt')).join(' | ');
      return (ctx === 'rep' || ctx === 'concat') ? `(${s})` : s;
    }
    case 'star': return render(n.sub, 'rep') + '*';
  }
  return '';
}

function nfaToRegex({ edges, start, stop }) {
  const START = -1, ACCEPT = -2;
  const E = new Map();
  const get = (a, b) => E.get(a)?.get(b) || null;
  const set = (a, b, re) => {
    if (!E.has(a)) E.set(a, new Map());
    if (!re) E.get(a).delete(b); else E.get(a).set(b, re);
  };
  const nodes = new Set([START, ACCEPT, start, stop]);
  for (const [from, list] of edges) for (const e of list) {
    nodes.add(from); nodes.add(e.to);
    const re = e.label ? lit(e.label) : EPS;
    set(from, e.to, alt(get(from, e.to), re));
  }
  set(START, start, EPS);
  set(stop, ACCEPT, EPS);
  const preds = n => [...nodes].filter(x => get(x, n));
  const succs = n => [...nodes].filter(x => get(n, x));
  for (const v of [...nodes]) {
    if (v === START || v === ACCEPT) continue;
    const loop = star(get(v, v));
    for (const i of preds(v)) {
      for (const o of succs(v)) {
        if (i === v && o === v) continue;
        const re = concat(concat(get(i, v), loop), get(v, o));
        set(i, o, alt(get(i, o), re));
      }
    }
    for (const i of preds(v)) set(i, v, null);
    set(v, v, null);
    nodes.delete(v);
    let total = 0;
    for (const m of E.values()) for (const re of m.values()) total += astSize(re);
    if (total > 30000) throw new Error('explosion during elimination size=' + total);
  }
  return get(START, ACCEPT) || EPS;
}

// modes -> rules
const modeOfRule = new Map();
(atn.modeToStartState || []).forEach((stObj, modeIdx) => {
  const startState = stObj.stateNumber;
  const seen = new Set(); const q = [startState];
  while (q.length) {
    const sn = q.pop();
    if (seen.has(sn)) continue;
    seen.add(sn);
    const st = atn.states[sn];
    if (st.constructor.name === 'RuleStartState') { if (!modeOfRule.has(st.ruleIndex)) modeOfRule.set(st.ruleIndex, modeIdx); continue; }
    for (const tr of st.transitions || []) if (tr.constructor.name === 'EpsilonTransition') q.push(tr.target.stateNumber);
  }
});
const tokenRules = [...modeOfRule.keys()].sort((a, b) => a - b);
const fragmentRules = [];
for (let i = 0; i < atn.ruleToStartState.length; i++) {
  if (!(atn.ruleToTokenType[i] > 0) && !modeOfRule.has(i)) fragmentRules.push(i);
}
console.error('token rules:', tokenRules.length, 'fragments:', fragmentRules.length);
console.error('mode1 rules:', tokenRules.filter(r => modeOfRule.get(r) === 1).map(r => vocab.getSymbolicName(atn.ruleToTokenType[r])));

const modeNames = ['DEFAULT_MODE', 'MODE1'];
let out = '// Reconstructed FCGLexer.g4 from lexer ATN (CC12 spike). Generated by atn2lexer.js.\nlexer grammar FCGLexer;\n\n';
const report = [];
function astSize(n) {
  if (!n) return 0;
  let s = 1;
  if (n.parts) for (const p of n.parts) s += astSize(p);
  if (n.sub) s += astSize(n.sub);
  return s;
}
const FALLBACK_PATTERNS = {
  BYTE_VALUE: "'\\'' ( '\\\\' . | ~['\\\\] )* '\\''",
  OCTAL_BYTE_VALUE: "'b\\'' '0o' [0-7_]+ '\\'' | '\\'' '0o' [0-7_]+ '\\''",
  HEX_BYTE_VALUE: "'b\\'' '0x' [0-9A-Fa-f_]+ '\\'' | '\\'' '0x' [0-9A-Fa-f_]+ '\\''",
  LITTLE_U_VALUE: "'\\\\u' [0-9A-Fa-f] [0-9A-Fa-f] [0-9A-Fa-f] [0-9A-Fa-f]",
  BIG_U_VALUE: "'\\\\U' [0-9A-Fa-f] [0-9A-Fa-f] [0-9A-Fa-f] [0-9A-Fa-f] [0-9A-Fa-f] [0-9A-Fa-f] [0-9A-Fa-f] [0-9A-Fa-f]",
};
// Hand patterns forced over conversion (exploded or unreadable):
// number families from fc-format NUMBER scanner split by kind,
// identifier unicode classes from grammars-v4 GoLexer heritage.
const DD = "[0-9] ([0-9_]* [0-9])?";
const EXP = "[eE] [+-]? [0-9] ([0-9_]* [0-9])?";
const HD = "[0-9A-Fa-f] ([0-9A-Fa-f_]* [0-9A-Fa-f])?";
const FORCE_PATTERNS = {
  IDENTIFIER: '[\\p{L}_] [\\p{L}\\p{Nd}_]*',
  FLOAT_LIT: `(${DD}) '.' (${DD})? (${EXP})? | (${DD}) (${EXP}) | '.' (${DD}) (${EXP})?`,
  DECIMAL_FLOAT_LIT: `(${DD}) '.' (${DD}) (${EXP})? | (${DD}) (${EXP}) | '.' (${DD}) (${EXP})?`,
  HEX_FLOAT_LIT: `'0x' (${HD}) '.' (${HD})? [pP] [+-]? (${DD}) | '0x' (${HD}) [pP] [+-]? (${DD}) | '0x' '.' (${HD}) [pP] [+-]? (${DD})`,
  IMAGINARY_LIT: `((${DD}) | (${DD}) '.' (${DD})? (${EXP})?) 'i'`,
  INTERPRETED_STRING_LIT: "'\"' ( '\\\\' . | ~[\"\\\\\\r\\n] )* '\"'",
  RUNE_LIT: "'\\'' ( '\\\\' . | ~['\\\\\\r\\n] )* '\\''",
  // Converted block-comment patterns lose .*? greediness (ATN has
  // no greediness for lexers) and swallow to the last '*/'.
  COMMENT: "'/*' .*? '*/'",
  COMMENT_NLSEMI: "'/*' .*? '*/'",
};
function emitRule(ruleIndex) {
  const tokenType = atn.ruleToTokenType[ruleIndex];
  const isToken = tokenType > 0;
  const name = isToken ? vocab.getSymbolicName(tokenType) : `FRAG${ruleIndex}`;
  const g = ruleGraph(ruleIndex);
  let pat;
  if (FORCE_PATTERNS[name]) {
    pat = FORCE_PATTERNS[name];
    report.push(`FORCE ${ruleIndex} ${name}`);
  } else {
    try {
      const re = nfaToRegex(g);
      if (astSize(re) > 4000) throw new Error('explosion size=' + astSize(re));
      pat = render(re, 'top') || "''";
      if (pat.length > 30000) throw new Error('explosion len=' + pat.length);
    } catch (e) {
      pat = FALLBACK_PATTERNS[name] || '.+?';
      report.push(`FALLBACK ${ruleIndex} ${name}: ${e.message} -> ${pat.slice(0, 60)}`);
    }
  }
  if (name === 'EOS') {
    pat = pat.replace("'\\u00-1' | ", '');
    pat = pat.replace("('/' '*' | ('/' '*' . | '/' '*' . .* .) .*) '*' '/'", "'/*' .*? '*/'");
  }
  const cmds = [];
  for (const ai of g.actions) {
    const a = atn.lexerActions[ai];
    if (a._channel !== undefined) cmds.push(`channel(${a._channel})`);
    else if (a._mode !== undefined) cmds.push(`mode(${modeNames[a._mode] || a._mode})`);
    else cmds.push(`/*action ${ai} ${a.constructor.name}*/`);
  }
  report.push(`${ruleIndex} ${name} tok=${tokenType} mode=${modeOfRule.get(ruleIndex)} actions=[${g.actions.join(',')}] cmds=${cmds.join(' ')}`);
  // Fragments may not carry lexer commands in .g4; commands found
  // while expanding a fragment are emitted on the token rule whose
  // inlined graph contains them (see report).
  // Commands require a single outermost alt: parenthesize top-level alts.
  let patStr = pat;
  const hasTopAlt = s => { let d = 0; for (let i = 0; i + 2 < s.length; i++) { const c = s[i]; if (c === '(') d++; else if (c === ')') d--; else if (c === '|' && d === 0) return true; } return false; };
  if (cmds.length && hasTopAlt(pat)) patStr = `(${pat})`;
  if (name === 'OTHER') patStr = ''; // empty-match token: commands only
  return `${isToken ? '' : 'fragment '}${name}:${patStr ? ' ' + patStr : ''}${isToken && cmds.length ? ' -> ' + cmds.join(', ') : ''};`;
}
// Fragment rules are inlined into token patterns by ruleGraph, so
// they are not emitted as separate rules (their end-actions, if
// any, are collected on the token rules that expand them).
out += '// fragments inlined; see lexer-rules-report.txt\n\n';
let curMode = 0;
for (const r of tokenRules) {
  const m = modeOfRule.get(r) || 0;
  if (m !== curMode) { out += `\nmode ${modeNames[m]};\n`; curMode = m; }
  out += emitRule(r) + '\n';
}
fs.writeFileSync(process.argv[2] || 'FCGLexer.g4', out);
fs.writeFileSync(process.argv[3] || 'lexer-rules-report.txt', report.join('\n'));
console.error('wrote FCGLexer.reconstructed.g4');
console.log(report.filter(l => /EOS|TERMINATOR|WS_|OTHER|COMMENT/.test(l)).join('\n'));
