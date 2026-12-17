// CC12 full reconstruction, parser side: transpile the methods of
// the generated JS FCGParser (ANTLR 4.9 output inside
// server_syntax.js) back into FCGParser.g4 alternatives.
//
// ANTLR generated JS follows rigid patterns (adaptivePredict
// switches with enterOuterAlt, do-while/for loops over sync+switch,
// LA-bitset optionals, match/rule calls, FailedPredicate guards).
// This extractor walks those patterns with a small block parser.
// It is a reconstruction aid, not a proof: equivalence is judged by
// ANTLR generation + corpus golden comparison (see README.md).
//
// Usage: SYNTAX_JS=<server_syntax.js> node js2g4.js <out.g4> [spikeParser.g4]
'use strict';
const fs = require('fs');
const path = require('path');

const bundlePath = process.env.SYNTAX_JS;
if (!bundlePath) { console.error('SYNTAX_JS required'); process.exit(2); }
const txt = fs.readFileSync(bundlePath, 'utf8');
const classStart = txt.indexOf('class FCGParser extends');
const classEnd = txt.indexOf('exports.FCGParser = FCGParser;', classStart);
// Method bodies live inside the class; statics (ruleNames etc.) come after.
const seg = txt.slice(classStart, classEnd);

// ruleNames from the static assignment in the bundle.
const rnMatch = /FCGParser\.ruleNames\s*=\s*\[([\s\S]*?)\];/.exec(txt.slice(classStart));
if (!rnMatch) { console.error('ruleNames not found'); process.exit(2); }
const ruleNames = [...rnMatch[1].matchAll(/"([A-Za-z0-9_]+)"/g)].map(m => m[1]);
const ruleSet = new Set(ruleNames);
console.error('rules:', ruleNames.length);

// ---------- low-level scanning (skip strings/comments) ----------
function skipString(s, i) {
  const q = s[i];
  i++;
  while (i < s.length) {
    if (s[i] === '\\') { i += 2; continue; }
    if (s[i] === q) return i + 1;
    i++;
  }
  return i;
}
function skipComment(s, i) {
  if (s[i] === '/' && s[i + 1] === '/') { while (i < s.length && s[i] !== '\n') i++; return i; }
  if (s[i] === '/' && s[i + 1] === '*') { const e = s.indexOf('*/', i + 2); return e < 0 ? s.length : e + 2; }
  return i;
}
function skipWsComments(s, i) {
  while (i < s.length) {
    if (/\s/.test(s[i])) { i++; continue; }
    if (s[i] === '/' && (s[i + 1] === '/' || s[i + 1] === '*')) { i = skipComment(s, i); continue; }
    break;
  }
  return i;
}
function matchDelim(s, i, open, close) {
  let depth = 0;
  while (i < s.length) {
    const c = s[i];
    if (c === '"' || c === "'" || c === '`') { i = skipString(s, i); continue; }
    if (c === '/' && (s[i + 1] === '/' || s[i + 1] === '*')) { i = skipComment(s, i); continue; }
    if (c === open) depth++;
    else if (c === close) { depth--; if (depth === 0) return i; }
    i++;
  }
  return -1;
}
function skipToSemi(s, i) {
  while (i < s.length) {
    const c = s[i];
    if (c === '"' || c === "'" || c === '`') { i = skipString(s, i); continue; }
    if (c === '/' && (s[i + 1] === '/' || s[i + 1] === '*')) { i = skipComment(s, i); continue; }
    if (c === ';') return i + 1;
    if (c === '{') { const e = matchDelim(s, i, '{', '}'); i = (e < 0 ? s.length : e + 1); continue; }
    i++;
  }
  return i;
}

// ---------- method extraction ----------
function methodBody(name) {
  const needle = '\n    ' + name + '(';
  const start = seg.indexOf(needle);
  if (start < 0) return null;
  const brace = seg.indexOf('{', start);
  const end = matchDelim(seg, brace, '{', '}');
  return seg.slice(brace + 1, end);
}

// ---------- sequence parser ----------
const report = { unknown: new Map(), customCalls: new Set() };
function noteUnknown(snippet) {
  const k = snippet.replace(/\s+/g, ' ').slice(0, 80);
  report.unknown.set(k, (report.unknown.get(k) || 0) + 1);
}

// Parse a switch starting at s[i] ('switch' keyword). Returns {cases:[{label, body}], end}
function parseSwitch(s, i) {
  // find '(' of condition
  let p = s.indexOf('(', i);
  const condEnd = matchDelim(s, p, '(', ')');
  const cond = s.slice(p + 1, condEnd);
  let b = skipWsComments(s, condEnd + 1);
  if (s[b] !== '{') return { cases: [], end: condEnd + 1, cond };
  const blockEnd = matchDelim(s, b, '{', '}');
  const inner = s.slice(b + 1, blockEnd);
  const cases = [];
  let j = 0;
  while (j < inner.length) {
    j = skipWsComments(inner, j);
    if (j >= inner.length) break;
    if (inner.startsWith('case ', j) || inner.startsWith('case\t', j)) {
      const colon = inner.indexOf(':', j);
      const label = inner.slice(j + 5, colon).trim();
      // body until matching 'break;' at depth 0 or next case/default or end
      let k = colon + 1;
      let depth = 0;
      const bodyStart = k;
      let bodyEnd = inner.length;
      while (k < inner.length) {
        const c = inner[k];
        if (c === '"' || c === "'" || c === '`') { k = skipString(inner, k); continue; }
        if (c === '/' && (inner[k + 1] === '/' || inner[k + 1] === '*')) { k = skipComment(inner, k); continue; }
        if (c === '{') depth++;
        else if (c === '}') depth--;
        else if (depth === 0 && inner.startsWith('break;', k)) { bodyEnd = k; break; }
        else if (depth === 0 && (inner.startsWith('case ', k) || inner.startsWith('default:', k))) { bodyEnd = k; break; }
        k++;
      }
      const bodyText = inner.slice(bodyStart, bodyEnd);
      // Fallthrough labels (LA switches) have empty bodies; the
      // shared body belongs to the last label of the fallthrough run.
      if (bodyText.trim() !== '') cases.push({ label, body: bodyText });
      j = bodyEnd;
      if (inner.startsWith('break;', j)) j += 6;
      continue;
    }
    if (inner.startsWith('default:', j)) {
      // skip default body to its break or end
      let k = j + 8;
      let depth = 0;
      while (k < inner.length) {
        const c = inner[k];
        if (c === '"' || c === "'" || c === '`') { k = skipString(inner, k); continue; }
        if (c === '{') depth++;
        else if (c === '}') depth--;
        else if (depth === 0 && inner.startsWith('break;', k)) { k += 6; break; }
        k++;
      }
      j = k;
      continue;
    }
    // stray tokens: skip char
    j++;
  }
  return { cases, end: blockEnd + 1, cond };
}

function parseSequence(s, opts = {}) {
  const elements = [];
  let i = 0;
  const push = el => { if (el) elements.push(el); };
  while (i < s.length) {
    i = skipWsComments(s, i);
    if (i >= s.length) break;
    const rest = s.slice(i);
    // block
    if (s[i] === '{') {
      const e = matchDelim(s, i, '{', '}');
      const inner = s.slice(i + 1, e);
      const sub = parseSequence(inner, opts);
      if (!opts.noFlatten) elements.push(...sub);
      else push('(' + sub.join(' ') + ')');
      i = e + 1;
      continue;
    }
    if (s[i] === '}') break;
    // do-while loop
    if (/^do\b/.test(rest)) {
      let b = skipWsComments(s, i + 2);
      if (s[b] === '{') {
        const e = matchDelim(s, b, '{', '}');
        const inner = parseSequence(s.slice(b + 1, e), { ...opts, inLoopBody: true });
        // ANTLR do-while loop over _alt: repeat while alt==1
        if (inner.length) push(`(${(opts.unwrapSingle ? inner : inner).join(' ')})*`);
        i = e + 1;
        // skip while(...);
        i = skipWsComments(s, i);
        if (s.startsWith('while', i)) {
          const p = s.indexOf('(', i);
          const pe = matchDelim(s, p, '(', ')');
          i = pe + 1;
          if (s[i] === ';') i++;
        }
        continue;
      }
    }
    // for(;;) / while(...) loops
    if (/^for\b/.test(rest) || /^while\b/.test(rest)) {
      const p = s.indexOf('(', i);
      const pe = matchDelim(s, p, '(', ')');
      let b = skipWsComments(s, pe + 1);
      if (s[b] === '{') {
        const e = matchDelim(s, b, '{', '}');
        let bodyText = s.slice(b + 1, e);
        // ANTLR pre-test loop shape: while(_alt!==EXIT){ if(_alt===1){ BODY } _alt=predict }
        const altIf = /^\s*if\s*\(\s*_alt\s*===?\s*1\s*\)\s*\{/.exec(bodyText);
        if (altIf) {
          const ob = bodyText.indexOf('{', altIf.index);
          const cb = matchDelim(bodyText, ob, '{', '}');
          bodyText = bodyText.slice(ob + 1, cb);
        }
        const innerEls = parseSequence(bodyText, { ...opts, inLoopBody: true });
        if (innerEls.length) push(`(${innerEls.join(' ')})*`);
        i = e + 1;
        continue;
      }
      i = skipToSemi(s, b);
      continue;
    }
    // switch
    if (/^switch\b/.test(rest)) {
      const sw = parseSwitch(s, i);
      const real = sw.cases;
      if (real.length === 1) {
        const bodyEls = caseBodyElements(real[0].body, opts);
        if (opts.inLoopBody) elements.push(...bodyEls);
        else if (bodyEls.length) push(`(${bodyEls.join(' ')})?`);
      } else if (real.length > 1) {
        const alts = real.map(c => caseBodyElements(c.body, opts).join(' '));
        push(`(${alts.join(' | ')})`);
      }
      i = sw.end;
      continue;
    }
    // if statement
    if (/^if\b/.test(rest)) {
      const p = s.indexOf('(', i);
      const pe = matchDelim(s, p, '(', ')');
      const cond = s.slice(p + 1, pe);
      let b = skipWsComments(s, pe + 1);
      let bodyText = '';
      let endPos;
      if (s[b] === '{') {
        const e = matchDelim(s, b, '{', '}');
        bodyText = s.slice(b + 1, e);
        endPos = e + 1;
      } else {
        endPos = skipToSemi(s, b);
        bodyText = s.slice(b, endPos);
      }
      // Optional else branch (consume it so it is not misparsed).
      let elseText = null;
      {
        let q = skipWsComments(s, endPos);
        if (s.startsWith('else', q) && !/[A-Za-z0-9_]/.test(s[q + 4] || '')) {
          q = skipWsComments(s, q + 4);
          if (s[q] === '{') {
            const e = matchDelim(s, q, '{', '}');
            elseText = s.slice(q + 1, e);
            endPos = e + 1;
          } else {
            const e2 = skipToSemi(s, q);
            elseText = s.slice(q, e2);
            endPos = e2;
          }
        }
      }
      if (/recoverInline/.test(bodyText)) {
        // Token-set match: if !(LA in set) recoverInline else consume
        // (required), or if (LA in set) { set-match } (optional).
        const toks = [...new Set([...cond.matchAll(/FCGParser\.([A-Z0-9_]+)/g)].map(x => x[1]))];
        if (toks.length) {
          const setText = toks.length === 1 ? toks[0] : `(${toks.join(' | ')})`;
          push(/^\s*!/.test(cond) ? setText : `(${setText})?`);
        }
      } else if (/createFailedPredicateException/.test(bodyText)) {
        const pred = predicateFromCond(cond);
        if (pred) push(`{${pred}}?`);
      } else {
        const bodyEls = parseSequence(bodyText, opts);
        if (elseText !== null) {
          const elseEls = parseSequence(elseText, opts);
          const alts = [bodyEls.join(' '), elseEls.join(' ')];
          push(`(${alts.join(' | ')})`);
        } else if (bodyEls.length) {
          push(`(${bodyEls.join(' ')})?`);
        }
      }
      i = endPos;
      continue;
    }
    // match / rule calls (with optional _localctx._x = prefix)
    let m = /^(?:_localctx\._[A-Za-z0-9_]+\s*=\s*)?this\.(match|[a-zA-Z_][a-zA-Z0-9_]*)\s*\(/.exec(rest);
        if (m) {
      const callee = m[1];
      const callStart = i + m[0].length - 1;
      const callEnd = matchDelim(s, callStart, '(', ')');
      const args = s.slice(callStart + 1, callEnd);
      if (callee === 'match') {
        const tm = /FCGParser\.([A-Z0-9_]+)/.exec(args);
        if (tm) push(tm[1]);
      } else if (ruleSet.has(callee)) {
        push(callee);
      } else if (['enterRule', 'exitRule', 'enterOuterAlt', 'enterRecursionRule', 'pushNewRecursionContext', 'triggerExitRuleEvent', 'sync', 'reportError', 'recover', 'createFailedPredicateException'].includes(callee)) {
        // boilerplate
      } else {
        report.customCalls.add(callee);
      }
      i = callEnd + 1;
      if (s[i] === ';') i++;
      continue;
    }
    // this._errHandler... / this._input... statements
    if (/^this\._/.test(rest)) { i = skipToSemi(s, i); continue; }
    // assignments / declarations / state
    if (/^(let|const|var)\b/.test(rest) || /^[A-Za-z_][A-Za-z0-9_.]*\s*=/.test(rest) || /^this\.state\b/.test(rest)) {
      i = skipToSemi(s, i);
      continue;
    }
    if (/^break;/.test(rest)) { i += 6; continue; }
    if (/^return\b/.test(rest)) break;
    if (/^throw\b/.test(rest)) { i = skipToSemi(s, i); continue; }
    // unknown: skip statement, note it
    noteUnknown(rest.slice(0, 60));
    i = skipToSemi(s, i);
  }
    return elements;
}

function predicateFromCond(cond) {
  // !(this.closingBracket()) -> p.closingBracket() in Go target
  // (generated rule methods have receiver p; the method itself is
  // handwritten in gen/closingbracket.go, mirroring FCGParserBase).
  const m = /this\.([a-zA-Z_][a-zA-Z0-9_]*)\(([^)]*)\)/.exec(cond);
  if (!m) return null;
  const fn = m[1];
  const args = m[2].replace('this._ctx', '').trim().replace(/\s*,\s*$/, '');
  return args ? `p.${fn}(${args})` : `p.${fn}()`;
}

// ANTLR sync-guard case: the whole case body is
//   sync; _la = LA(1); if (_la === TOK) { match TOK }
// meaning the alternative is exactly TOK (required), not optional.
function caseBodySingleGuardToken(body) {
  let cleaned = body
    .replace(/this\.state\s*=\s*\d+\s*;/g, '')
    .replace(/this\._errHandler\.sync\(this\)\s*;/g, '')
    .replace(/_la\s*=\s*this\._input\.LA\(1\)\s*;/g, '')
    .replace(/this\.enterOuterAlt\([^)]*\);/g, '')
    .trim();
  while (cleaned.startsWith('{') || cleaned.endsWith('}')) {
    if (cleaned.startsWith('{')) cleaned = cleaned.slice(1).trim();
    if (cleaned.endsWith('}')) cleaned = cleaned.slice(0, -1).trim();
  }
  const m = /^if\s*\(\s*(?:_la|this\._input\.LA\(1\))\s*===\s*FCGParser\.([A-Z0-9_]+)\)[\s{]*this\.match\(FCGParser\.([A-Z0-9_]+)\)\s*;?[\s}]*$/.exec(cleaned);
  if (m && m[1] === m[2]) return m[1];
  return null;
}
function caseBodyElements(body, opts) {
  const tok = caseBodySingleGuardToken(body);
  if (tok) return [tok];
  return parseSequence(body, opts);
}

// Split a switch body text into cases with bodies (used by rule-level parsing).
function switchCasesOf(swText) {
  const sw = parseSwitch(swText, 0);
  return sw;
}

function parseRuleAlternatives(body, ruleName) {
  // body = method body (without outer braces). Extract try block.
  let inner = body;
  const tryIdx = body.indexOf('try');
  if (tryIdx >= 0) {
    const brace = body.indexOf('{', tryIdx);
    const end = matchDelim(body, brace, '{', '}');
    inner = body.slice(brace + 1, end);
  }
  // Left-recursive?
  if (/pushNewRecursionContext/.test(inner)) {
    return parseLeftRecursive(inner);
  }
  // Find first meaningful construct: if it's a switch with enterOuterAlt cases -> alternatives.
  // Scan prefix statements to locate first switch.
  let probe = inner;
  // strip leading boilerplate statements crudely by scanning for 'switch' that has enterOuterAlt nearby
  const swIdx = probe.indexOf('switch');
  if (swIdx >= 0) {
    // only treat as rule alternatives if switch appears before any match/rule-call element
    const before = probe.slice(0, swIdx);
    const hasElementBefore = /this\.(match|[a-z][a-zA-Z0-9_]*)\(/.test(before.replace(/this\.(state|_errHandler|_input|enterRule|enterOuterAlt|exitRule|triggerExitRuleEvent)/g, ''));
    if (!hasElementBefore) {
      const sw = parseSwitch(probe, swIdx);
      const isAlt = sw.cases.some(c => /enterOuterAlt/.test(c.body));
      if (isAlt && sw.cases.length >= 1) {
        return sw.cases.map(c => caseBodyElements(c.body, {}).join(' '));
      }
    }
  }
  const els = parseSequence(inner);
    return [els.join(' ')];
}

function parseLeftRecursive(inner) {
  // Split at loop: primary part ends before "while (_alt" loop head pattern's switch.
  // Generated shape: primary switch/seq, then _alt = adaptivePredict(...); while(_alt!==2){ if(_alt===1){ ... switch(dec) cases ...} }
  const whileIdx = inner.indexOf('while (_alt');
  const primaryText = whileIdx >= 0 ? inner.slice(0, whileIdx) : inner;
  const loopText = whileIdx >= 0 ? inner.slice(whileIdx) : '';
  // Primary alternatives: LA-switch or adaptive switch with enterOuterAlt, else sequence.
  let primaries;
  const swIdx = primaryText.indexOf('switch');
  if (swIdx >= 0) {
    const sw = parseSwitch(primaryText, swIdx);
    primaries = sw.cases.map(c => caseBodyElements(c.body, {}).join(' '));
  } else {
    primaries = [parseSequence(primaryText).join(' ')];
  }
  // Loop alternatives from the loop switch.
  const loopAlts = [];
  const lswIdx = loopText.indexOf('switch');
  if (lswIdx >= 0) {
    const sw = parseSwitch(loopText, lswIdx);
    for (const c of sw.cases) {
      const precM = /precpred\(this\._ctx,\s*(\d+)\)/.exec(c.body);
      const prec = precM ? parseInt(precM[1], 10) : 0;
      const els = parseSequence(c.body).filter(e => !e.includes('precpred'));
      loopAlts.push({ prec, els });
    }
  }
  loopAlts.sort((a, b) => b.prec - a.prec);
  return [...primaries, ...loopAlts.map(a => a.els.join(' '))];
}

function ruleTextFromSpike(name) {
  const spikePath = process.argv[3];
  if (!spikePath) return null;
  const g4 = fs.readFileSync(spikePath, 'utf8');
  const idx = g4.indexOf(`\n${name}:`);
  if (idx < 0) return null;
  const semi = g4.indexOf(';', idx);
  let text = g4.slice(idx + 1 + name.length + 1, semi).trim();
  // Spike grammar was combined (implicit literals); in the split
  // parser grammar string literals must resolve via tokenVocab,
  // and our lexer spells multi-char ops as char sequences, so the
  // .tokens file has no literal entries. Rewrite to token names.
  const litToToken = {
    '(': 'L_PAREN', ')': 'R_PAREN', ',': 'COMMA', '!': 'EXCLAMATION', '~': 'BIT_NOT',
    '+': 'PLUS', '-': 'MINUS', '*': 'STAR', '/': 'DIV', '%': 'MOD', '&': 'AND', '^': 'XOR',
    '|': 'OR', '==': 'EQUALS', '!=': 'NOT_EQUALS', '<': 'LESS', '<=': 'LESS_OR_EQUALS',
    '>': 'GREATER', '>=': 'GREATER_OR_EQUALS', '&&': 'LOGICAL_AND', '||': 'LOGICAL_OR',
    '.': 'DOT', '[': 'L_BRACKET', ']': 'R_BRACKET', '{': 'L_CURLY', '}': 'R_CURLY', ':': 'COLON',
  };
  text = text.replace(/'([^']*)'/g, (m, lit) => litToToken[lit] || m);
  return text;
}

const outLines = [];
outLines.push('// Reconstructed FCGParser.g4 from generated JS (CC12 full). Generated by js2g4.js.');
outLines.push('parser grammar FCGParser;');
outLines.push('');
outLines.push('options { tokenVocab = FCGLexer; }');
outLines.push('');

const ruleTexts = new Map();
for (const name of ruleNames) {
  let alts = null;
  if (name === 'expression') {
    const spike = ruleTextFromSpike('expression');
    if (spike) { ruleTexts.set(name, spike); continue; }
  }
  const body = methodBody(name);
    if (!body) { console.error('MISSING method', name); ruleTexts.set(name, ''); continue; }
  try {
    alts = parseRuleAlternatives(body, name);
    // statementList: JS do-while executes the body at least once and
    // codeBlock's optional entry relies on statementList being
    // non-nullable for prediction; the leading SEMI/EOS/predicate
    // group is optional per iteration. Verified against oracle trees.
    if (name === 'statementList') {
      alts = ['(((SEMI | EOS | {p.closingBracket()}?)?) statement eos)+'];
    }
    // aliasStmt: JS writes binary ops in prefix form ("AND aliasStmt")
    // with precpred; ANTLR requires infix left-recursion to recognise
    // the rule. Forced infix form (AND binds tighter than OR, matching
    // precpred 3 vs 2 in the JS sempred dispatch).
    if (name === 'aliasStmt') {
      alts = ['aliasStmt AND aliasStmt', 'aliasStmt OR aliasStmt', 'L_PAREN aliasStmt R_PAREN', 'domainType'];
    }
  } catch (e) {
    console.error('EXTRACT FAIL', name, e.message);
    alts = [''];
  }
  ruleTexts.set(name, alts.join(' | '));
}
for (const name of ruleNames) outLines.push(`${name}: ${ruleTexts.get(name)};`);

const outPath = process.argv[2];
fs.writeFileSync(outPath, outLines.join('\n') + '\n');
console.error('wrote', outPath);
console.error('custom calls:', [...report.customCalls].join(', '));
console.error('unknown stmts:', [...report.unknown.entries()].sort((a, b) => b[1] - a[1]).slice(0, 15).map(([k, v]) => `${v}x ${k}`).join('\n'));
