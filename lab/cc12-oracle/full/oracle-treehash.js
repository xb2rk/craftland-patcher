// JS oracle canonical tree hashes for full-parser equivalence.
const fs = require('fs');
const path = require('path');
const crypto = require('crypto');
const patchedPath = process.env.ORACLE_PATCHED_JS || 'C:/Users/N0BODY/AppData/Local/Temp/cc12-antlr-oracle/server_syntax.patched.js';
const mods = require(patchedPath);
const { FCGParser } = mods.parser;
const { FCGLexer } = mods.lexer;
const antlr4 = mods.runtime;
const [root, outTsv] = process.argv.slice(2);
const files = [];
(function walk(d) {
  for (const e of fs.readdirSync(d, { withFileTypes: true })) {
    const p = path.join(d, e.name);
    if (e.isDirectory()) walk(p);
    else if (/\.(fcg|fcc|fcgt)$/.test(e.name)) files.push(p);
  }
})(root);
files.sort();
function canonical(ctx, parser, parts) {
  if (ctx.symbol) {
    parts.push(`T${ctx.symbol.type}:${JSON.stringify(ctx.symbol.text)}`);
    return;
  }
  const name = parser.ruleNames[ctx.ruleIndex];
  parts.push(`R${name}[`);
  (ctx.children || []).forEach((c, i) => {
    if (i > 0) parts.push(',');
    canonical(c, parser, parts);
  });
  parts.push(']');
}
const lines = [];
for (const file of files) {
  const text = fs.readFileSync(file, 'utf8');
  const lexer = new FCGLexer(antlr4.CharStreams.fromString(text));
  const stream = new antlr4.CommonTokenStream(lexer);
  const parser = new FCGParser(stream);
  let errCount = 0;
  const listener = {
    syntaxError: () => { errCount++; },
    reportAmbiguity: () => {}, reportAttemptingFullContext: () => {}, reportContextSensitivity: () => {},
  };
  lexer.removeErrorListeners(); lexer.addErrorListener(listener);
  parser.removeErrorListeners(); parser.addErrorListener(listener);
  let tree = null;
  try { tree = parser.sourceFile(); } catch (e) { errCount++; }
  const parts = [];
  if (tree) canonical(tree, parser, parts);
  const hash = crypto.createHash('sha256').update(parts.join('')).digest('hex');
  lines.push(`${path.relative(root, file)}\t${hash}\t${errCount}`);
}
fs.writeFileSync(outTsv, lines.join('\n') + '\n');
console.error('files', files.length);
