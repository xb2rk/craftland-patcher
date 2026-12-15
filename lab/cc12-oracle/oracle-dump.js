// CC12 Phase-1 oracle: dump token/tree/error goldens from the REAL
// ANTLR parser inside the Craftland VS Code extension
// (craftlandstudio.ffugclanguage, dist/server_syntax.js).
//
// The bundle's webpack entry starts an LSP server and exports
// nothing, so this loader patches the entry point IN MEMORY ONLY:
// the last __webpack_require__(6961) (server main) is replaced with
// the generated-parser modules (parser 2737, lexer 9938, antlr
// runtime 352), and the 8762 side-effect require is dropped. The
// extension file on disk is never modified.
//
// Usage:
//   SYNTAX_JS=<path to server_syntax.js> node oracle-dump.js <outDir> <file.fcg> [more files...]
//
// Output per input file: <outDir>/<basename>.golden.json with
// source sha256, ATN identity (once, in atn.json), token stream
// (type/symbolic name/text/channel/span/line/col), syntax errors,
// and the full parse tree (rules, terminals, error nodes).
'use strict';
const fs = require('fs');
const os = require('os');
const path = require('path');
const crypto = require('crypto');

function replaceLast(haystack, needle, replacement) {
  const i = haystack.lastIndexOf(needle);
  if (i < 0) throw new Error('needle not found: ' + needle);
  return haystack.slice(0, i) + replacement + haystack.slice(i + needle.length);
}

function loadModules(bundlePath) {
  let src = fs.readFileSync(bundlePath, 'utf8');
  src = replaceLast(src, '__webpack_require__(6961)',
    '({parser:__webpack_require__(2737),lexer:__webpack_require__(9938),runtime:__webpack_require__(352)})');
  src = replaceLast(src, '__webpack_require__(8762);',
    '/* cc12 oracle: skip server entry side effects */');
  const cacheDir = path.join(os.tmpdir(), 'cc12-antlr-oracle');
  fs.mkdirSync(cacheDir, { recursive: true });
  const patchedPath = path.join(cacheDir, 'server_syntax.patched.js');
  fs.writeFileSync(patchedPath, src);
  delete require.cache[patchedPath];
  return require(patchedPath);
}

function atnIdentity(serialized) {
  const buf = Buffer.from(serialized, 'utf16le');
  return {
    chars: serialized.length,
    sha256utf16le: crypto.createHash('sha256').update(buf).digest('hex'),
  };
}

function main() {
  const bundlePath = process.env.SYNTAX_JS;
  if (!bundlePath) { console.error('SYNTAX_JS env is required'); process.exit(2); }
  const [outDir, ...files] = process.argv.slice(2);
  if (!outDir || files.length === 0) { console.error('usage: oracle-dump.js <outDir> <files...>'); process.exit(2); }
  fs.mkdirSync(outDir, { recursive: true });

  const mods = loadModules(bundlePath);
  const { FCGParser } = mods.parser;
  const { FCGLexer } = mods.lexer;
  const antlr4 = mods.runtime;

  fs.writeFileSync(path.join(outDir, 'atn.json'), JSON.stringify({
    bundle: path.basename(bundlePath),
    bundleSha256: crypto.createHash('sha256').update(fs.readFileSync(bundlePath)).digest('hex'),
    parser: atnIdentity(FCGParser._serializedATN),
    lexer: atnIdentity(FCGLexer._serializedATN),
    parserRuleNames: FCGParser.ruleNames,
  }, null, 2));

  for (const file of files) {
    const text = fs.readFileSync(file, 'utf8');
    const input = antlr4.CharStreams.fromString(text);
    const lexer = new FCGLexer(input);
    const tokens = new antlr4.CommonTokenStream(lexer);
    const errors = [];
    const listener = (who) => ({
      syntaxError: (recognizer, offending, line, col, msg) =>
        errors.push({ who, line, col, msg: String(msg) }),
      reportAmbiguity: () => {},
      reportAttemptingFullContext: () => {},
      reportContextSensitivity: () => {},
    });
    lexer.removeErrorListeners();
    lexer.addErrorListener(listener('lexer'));
    tokens.fill();
    const vocab = lexer.vocabulary;

    const parser = new FCGParser(tokens);
    parser.removeErrorListeners();
    parser.addErrorListener(listener('parser'));
    let tree = null, parseErr = null;
    try { tree = parser.sourceFile(); } catch (e) { parseErr = String((e && e.stack) || e); }

    const tokName = (t) => {
      try { return vocab.getSymbolicName(t.type) || ('T' + t.type); }
      catch (e) { return 'T' + t.type; }
    };
    const tokenDump = tokens.tokens.map(t => ({
      type: t.type, name: tokName(t), text: t.text, channel: t.channel,
      start: t.start, stop: t.stop, line: t.line, col: t.column,
    }));

    function dumpNode(ctx) {
      if (ctx == null) return null;
      if (ctx.symbol) { // terminal / error node
        const s = ctx.symbol;
        return { token: s.text, type: s.type, name: tokName(s), channel: s.channel, start: s.start, stop: s.stop, error: !!ctx.isErrorNode };
      }
      const rule = ctx.ruleIndex !== undefined ? parser.ruleNames[ctx.ruleIndex] : ctx.constructor.name;
      const children = (ctx.children || []).map(dumpNode).filter(Boolean);
      return { rule, children };
    }

    const golden = {
      file: path.basename(file),
      sourceSha256: crypto.createHash('sha256').update(Buffer.from(text, 'utf8')).digest('hex'),
      sourceChars: text.length,
      errors,
      parseErr,
      atEOF: tokens.LT(1) && tokens.LT(1).type === -1,
      tokens: tokenDump,
      tree: tree ? dumpNode(tree) : null,
    };
    const outFile = path.join(outDir, path.basename(file) + '.golden.json');
    fs.writeFileSync(outFile, JSON.stringify(golden, null, 1));
    console.error(`${path.basename(file)}: ${tokenDump.length} tokens, ${errors.length} errors, eof=${golden.atEOF} -> ${outFile}`);
  }
}

main();
