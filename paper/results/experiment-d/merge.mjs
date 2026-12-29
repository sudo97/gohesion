// Merges the source files of one TypeScript package directory into one module.
//
//   node merge.mjs <typescript module dir> <source dir> <output file>
//
// Uses the TypeScript checker, so names are resolved rather than matched as text:
//  1. Files are concatenated in alphabetical order.
//  2. Import declarations, re-exports (`export ... from`) and export lists
//     (`export { a as b }`) are dropped. `export` on a declaration stays.
//  3. A reference to another file's declaration, whether through a named import
//     (`foo`, also when aliased) or a namespace import (`util.foo`), becomes a plain
//     reference to that declaration.
//  4. When a top-level name is declared in several files, the first file keeps it
//     and later ones are renamed to `name$file`. A name is also renamed when a
//     moved reference would be captured by a local variable, or when the name would
//     hide a global that another file uses.
// The result is type-checked; new "cannot find name"-like errors are reported.
import { createRequire } from "node:module";
import fs from "node:fs";
import path from "node:path";

const [tsDir, srcDir, outFile] = process.argv.slice(2);
const ts = createRequire(import.meta.url)(path.resolve(tsDir));
const dir = path.resolve(srcDir);
const files = fs.readdirSync(dir).filter((f) => f.endsWith(".ts") && !f.endsWith(".d.ts") && !/\.(test|spec)\./.test(f)).sort();
const paths = files.map((f) => path.join(dir, f));
const options = {
  strict: true, noEmit: true, skipLibCheck: true, types: [],
  target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.NodeNext, moduleResolution: ts.ModuleResolutionKind.NodeNext,
  lib: ["lib.esnext.d.ts", "lib.dom.d.ts"], customConditions: ["@zod/source"],
};
const program = ts.createProgram(paths, options);
const checker = program.getTypeChecker();
const sources = paths.map((p) => program.getSourceFile(p));
const inPackage = new Set(sources);

const unalias = (s) => (s && s.flags & ts.SymbolFlags.Alias ? checker.getAliasedSymbol(s) : s);
const topStatement = (node) => { while (!ts.isSourceFile(node.parent)) node = node.parent; return node; };
const isTopLevel = (decl) => {
  let n = decl;
  while (ts.isVariableDeclaration(n) || ts.isVariableDeclarationList(n) || ts.isBindingElement(n) || ts.isObjectBindingPattern(n) || ts.isArrayBindingPattern(n)) n = n.parent;
  return ts.isSourceFile(n.parent) && !ts.isImportDeclaration(n) && !ts.isExportDeclaration(n);
};
// The package file that declares the symbol at top level, if any.
const owner = (symbol) => {
  const d = symbol?.declarations?.find((x) => inPackage.has(x.getSourceFile()) && !ts.isSourceFile(x) && isTopLevel(x));
  return d?.getSourceFile();
};
const isIntraDrop = (st) => ts.isImportDeclaration(st) || ts.isExportDeclaration(st);

const declared = new Map(); // name -> Set of source files
const references = []; // {file, start, end, symbol, foreign, shorthand, statement}
const globalsUsed = new Map(); // global name -> Set of files using it
const problems = [];

for (const sf of sources) {
  const visit = (node) => {
    if (isIntraDrop(node)) return;
    if (ts.isExportAssignment(node)) { problems.push(`${sf.fileName}: unsupported export form`); return; }
    if (ts.isImportTypeNode(node)) problems.push(`${sf.fileName}: import() type`);
    if (ts.isPropertyAccessExpression(node) || ts.isQualifiedName(node)) {
      const left = ts.isQualifiedName(node) ? node.left : node.expression;
      const right = ts.isQualifiedName(node) ? node.right : node.name;
      if (ts.isIdentifier(left)) {
        const s = checker.getSymbolAtLocation(left);
        if (s?.declarations?.some(ts.isNamespaceImport)) {
          const target = unalias(checker.getSymbolAtLocation(right));
          if (!owner(target)) problems.push(`${sf.fileName}: unresolved ${node.getText()}`);
          else references.push({ sf, start: node.getStart(sf), end: node.end, symbol: target, foreign: owner(target) !== sf, statement: topStatement(node) });
          return;
        }
      }
    }
    if (ts.isIdentifier(node)) {
      const shorthand = ts.isShorthandPropertyAssignment(node.parent) && node.parent.name === node;
      const own = shorthand ? checker.getShorthandAssignmentValueSymbol(node.parent) : checker.getSymbolAtLocation(node);
      if (own?.declarations?.some(ts.isNamespaceImport)) { problems.push(`${sf.fileName}: namespace ${node.text} used as a value`); return; }
      const s = unalias(own);
      const o = owner(s);
      if (o) references.push({ sf, start: node.getStart(sf), end: node.end, symbol: s, foreign: o !== sf, shorthand, statement: topStatement(node) });
      else if (s?.declarations && !s.parent && s.declarations.every((d) => program.isSourceFileDefaultLibrary(d.getSourceFile())))
        (globalsUsed.get(node.text) ?? globalsUsed.set(node.text, new Set()).get(node.text)).add(sf);
      return;
    }
    ts.forEachChild(node, visit);
  };
  sf.statements.forEach(visit);
}
const symbols = new Map(); // symbol -> owner file
for (const r of references) symbols.set(r.symbol, owner(r.symbol));
for (const [s, o] of symbols) (declared.get(s.name) ?? declared.set(s.name, new Set()).get(s.name)).add(o);
if (problems.length) { console.error([...new Set(problems)].join("\n")); process.exit(1); }

// Names bound anywhere inside a top-level statement, apart from the statement's own.
const locals = new Map();
const localNames = (statement) => {
  if (locals.has(statement)) return locals.get(statement);
  const names = new Set();
  const visit = (n) => {
    if ((ts.isParameter(n) || ts.isVariableDeclaration(n) || ts.isBindingElement(n) || ts.isFunctionDeclaration(n) || ts.isTypeParameterDeclaration(n) || ts.isFunctionExpression(n) || ts.isClassExpression(n)) && n.name && ts.isIdentifier(n.name) && !(isTopLevel(n))) names.add(n.name.text);
    if (ts.isInferTypeNode(n)) names.add(n.typeParameter.name.text);
    ts.forEachChild(n, visit);
  };
  visit(statement);
  locals.set(statement, names);
  return names;
};

const finalName = new Map();
const renamed = { clash: [], capture: [], global: [] };
const suffix = (sf) => "$" + path.basename(sf.fileName, ".ts").replace(/[^A-Za-z0-9]/g, "_");
for (const [s, o] of symbols) {
  const first = [...declared.get(s.name)].sort((a, b) => sources.indexOf(a) - sources.indexOf(b))[0];
  const captured = references.some((r) => r.symbol === s && r.foreign && localNames(r.statement).has(s.name));
  const hidesGlobal = [...(globalsUsed.get(s.name) ?? [])].some((f) => f !== o);
  const reason = first !== o ? "clash" : captured ? "capture" : hidesGlobal ? "global" : null;
  if (reason) renamed[reason].push(`${s.name} (${path.basename(o.fileName)})`);
  finalName.set(s, reason ? s.name + suffix(o) : s.name);
}

let merged = "";
let droppedStatements = 0;
for (const sf of sources) {
  const edits = references.filter((r) => r.sf === sf).map((r) => {
    const name = finalName.get(r.symbol);
    const old = sf.text.slice(r.start, r.end);
    return { start: r.start, end: r.end, text: r.shorthand && old !== name ? `${old}: ${name}` : name };
  });
  for (const st of sf.statements) if (isIntraDrop(st)) { edits.push({ start: st.getStart(sf), end: st.end, text: "" }); droppedStatements++; }
  edits.sort((a, b) => b.start - a.start);
  let text = sf.text;
  for (const e of edits) text = text.slice(0, e.start) + e.text + text.slice(e.end);
  merged += `// ---- ${path.basename(sf.fileName)} ----\n${text}\n`;
}
fs.mkdirSync(path.dirname(path.resolve(outFile)), { recursive: true });
fs.writeFileSync(outFile, merged);

// Name-resolution errors would mean the merge lost or misdirected a reference.
const after = ts.createProgram([path.resolve(outFile)], options);
const errors = (p) => ts.getPreEmitDiagnostics(p).filter((d) => d.category === ts.DiagnosticCategory.Error);
const describe = (d) => `TS${d.code} ${d.file ? path.basename(d.file.fileName) + ":" + (d.file.getLineAndCharacterOfPosition(d.start).line + 1) : ""} ${ts.flattenDiagnosticMessageText(d.messageText, " ").slice(0, 160)}`;
const before = errors(program).filter((d) => !d.file || inPackage.has(d.file));
const now = errors(after);
console.log(JSON.stringify({
  files: files.length, lines: merged.split("\n").length, droppedImportAndExportStatements: droppedStatements,
  topLevelSymbols: symbols.size, movedReferences: references.filter((r) => r.foreign).length, renamed,
  typeErrorsBefore: before.map(describe), typeErrorsAfter: now.map(describe),
}, null, 2));
