// Merges a TypeScript program into one module and finds what its entry point reaches.
//
//   node merge.mjs <typescript module dir> <tsconfig.json> <source dir> <output file>
//
// The merge follows experiment-d/merge.mjs: the TypeScript checker resolves every
// name, files are concatenated in alphabetical order of their path, imports between
// the files are dropped, and references to another file's declaration become plain
// references. Two things differ, because this is a program in several directories
// that uses npm packages:
//  - Imports of packages stay. One module cannot import the same binding twice, so
//    a binding that several files import from the same package is kept once.
//  - When a name is declared or imported with different meanings in several files,
//    the first file keeps it and later ones are renamed to `name$path_to_file`.
//
// Reachability is computed on the merged file. The roots are the statements that
// are not declarations. A declaration is reachable when a root or a reachable
// declaration mentions it, as a value or as a type. Prints a JSON report.
import { createRequire } from "node:module";
import fs from "node:fs";
import path from "node:path";

const [tsDir, tsconfig, srcDir, outFile] = process.argv.slice(2);
const ts = createRequire(import.meta.url)(path.resolve(tsDir));
const dir = path.resolve(srcDir);
const rel = (sf) => path.relative(dir, sf.fileName).split(path.sep).join("/");
const files = fs.readdirSync(dir, { recursive: true }).filter((f) => f.endsWith(".ts") && !f.endsWith(".d.ts") && !/\.(test|spec)\./.test(f)).sort();
const { paths: aliases, baseUrl } = ts.readConfigFile(tsconfig, ts.sys.readFile).config.compilerOptions;
const options = {
  strict: true, noEmit: true, skipLibCheck: true, types: [],
  target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext, moduleResolution: ts.ModuleResolutionKind.Bundler,
  lib: ["lib.esnext.d.ts", "lib.dom.d.ts"], baseUrl: path.resolve(path.dirname(tsconfig), baseUrl), paths: aliases,
};
const program = ts.createProgram(files.map((f) => path.join(dir, f)), options);
const checker = program.getTypeChecker();
const sources = files.map((f) => program.getSourceFile(path.join(dir, f)));
const inProgram = new Set(sources);
const problems = [];

const topStatement = (node) => { while (!ts.isSourceFile(node.parent)) node = node.parent; return node; };
const isTopLevel = (decl) => {
  let n = decl;
  while (ts.isVariableDeclaration(n) || ts.isVariableDeclarationList(n) || ts.isBindingElement(n) || ts.isObjectBindingPattern(n) || ts.isArrayBindingPattern(n)) n = n.parent;
  return ts.isSourceFile(n.parent) && !ts.isImportDeclaration(n) && !ts.isExportDeclaration(n);
};
const isPackageImport = (st) => {
  if (!ts.isImportDeclaration(st)) return false;
  const target = ts.resolveModuleName(st.moduleSpecifier.text, st.getSourceFile().fileName, options, ts.sys).resolvedModule;
  const internal = target && inProgram.has(program.getSourceFile(target.resolvedFileName));
  if (!internal && /^[.~]/.test(st.moduleSpecifier.text)) problems.push(`${rel(st.getSourceFile())}: unresolved ${st.moduleSpecifier.text}`);
  return !internal;
};

// Every top-level binding of the merged module: a project declaration, or one
// binding of a package. Imports of the same package binding share an entity.
const entities = new Map(); // key -> {name, owner, imported}
const bySymbol = new Map(); // project symbol -> entity
const projectEntity = (symbol) => {
  if (bySymbol.has(symbol)) return bySymbol.get(symbol);
  const d = symbol?.declarations?.find((x) => inProgram.has(x.getSourceFile()) && !ts.isSourceFile(x) && isTopLevel(x));
  const entity = d && { name: symbol.name, owner: d.getSourceFile(), imported: false };
  bySymbol.set(symbol, entity);
  if (entity) entities.set(symbol, entity);
  return entity;
};
const bindingsOf = (st) => {
  const out = [];
  const clause = st.importClause;
  if (clause?.name) out.push({ node: clause, local: clause.name.text, remote: "default", typeOnly: clause.isTypeOnly });
  if (clause?.namedBindings && ts.isNamespaceImport(clause.namedBindings)) out.push({ node: clause.namedBindings, local: clause.namedBindings.name.text, remote: "*", typeOnly: clause.isTypeOnly });
  else for (const s of clause?.namedBindings?.elements ?? []) out.push({ node: s, local: s.name.text, remote: (s.propertyName ?? s.name).text, typeOnly: clause.isTypeOnly || s.isTypeOnly });
  return out;
};
const importEntity = (sf, st, b) => {
  const key = `${st.moduleSpecifier.text}|${b.remote}|${b.local}`;
  if (!entities.has(key)) entities.set(key, { name: b.local, owner: sf, imported: true, uses: 0 });
  return entities.get(key);
};

const packageImports = []; // {sf, st, bindings: [{entity, ...}]}
const importNode = new Map(); // import binding node -> entity
for (const sf of sources) for (const st of sf.statements) {
  if (ts.isExportDeclaration(st) || ts.isExportAssignment(st)) problems.push(`${rel(sf)}: unsupported export form`);
  if (!isPackageImport(st)) continue;
  const bindings = bindingsOf(st).map((b) => ({ ...b, entity: importEntity(sf, st, b) }));
  for (const b of bindings) { b.entity.uses++; importNode.set(b.node, b.entity); }
  packageImports.push({ sf, st, bindings });
}

const references = [];
const globalsUsed = new Map();
for (const sf of sources) {
  const visit = (node) => {
    if (ts.isImportDeclaration(node)) return;
    if (ts.isImportTypeNode(node) || (ts.isCallExpression(node) && node.expression.kind === ts.SyntaxKind.ImportKeyword)) problems.push(`${rel(sf)}: import()`);
    if (ts.isIdentifier(node)) {
      const shorthand = ts.isShorthandPropertyAssignment(node.parent) && node.parent.name === node;
      const own = shorthand ? checker.getShorthandAssignmentValueSymbol(node.parent) : checker.getSymbolAtLocation(node);
      let entity = own?.declarations?.map((d) => importNode.get(d)).find(Boolean);
      const s = !entity && own && own.flags & ts.SymbolFlags.Alias ? checker.getAliasedSymbol(own) : own;
      if (!entity && s) entity = projectEntity(s);
      if (entity) references.push({ sf, start: node.getStart(sf), end: node.end, entity, foreign: entity.owner !== sf, shorthand, statement: topStatement(node) });
      else if (own?.declarations?.some(ts.isNamespaceImport)) problems.push(`${rel(sf)}: namespace import ${node.text}`);
      else if (s?.declarations && !s.parent && s.declarations.every((d) => program.isSourceFileDefaultLibrary(d.getSourceFile())))
        (globalsUsed.get(node.text) ?? globalsUsed.set(node.text, new Set()).get(node.text)).add(sf);
      return;
    }
    ts.forEachChild(node, visit);
  };
  sf.statements.forEach(visit);
}
if (problems.length) { console.error([...new Set(problems)].join("\n")); process.exit(1); }

const locals = new Map();
const localNames = (statement) => {
  if (locals.has(statement)) return locals.get(statement);
  const names = new Set();
  const visit = (n) => {
    if ((ts.isParameter(n) || ts.isVariableDeclaration(n) || ts.isBindingElement(n) || ts.isFunctionDeclaration(n) || ts.isTypeParameterDeclaration(n) || ts.isFunctionExpression(n) || ts.isClassExpression(n)) && n.name && ts.isIdentifier(n.name) && !isTopLevel(n)) names.add(n.name.text);
    ts.forEachChild(n, visit);
  };
  visit(statement);
  locals.set(statement, names);
  return names;
};

const renamed = { clash: [], capture: [], global: [] };
const suffix = (sf) => "$" + rel(sf).replace(/\.ts$/, "").replace(/[^A-Za-z0-9]/g, "_");
const ordered = [...entities.values()].sort((a, b) => sources.indexOf(a.owner) - sources.indexOf(b.owner));
const taken = new Map();
for (const e of ordered) {
  const captured = references.some((r) => r.entity === e && r.foreign && localNames(r.statement).has(e.name));
  const hidesGlobal = [...(globalsUsed.get(e.name) ?? [])].some((f) => f !== e.owner);
  const reason = taken.has(e.name) ? "clash" : captured ? "capture" : hidesGlobal ? "global" : null;
  if (reason) renamed[reason].push(`${e.name} (${rel(e.owner)}${e.imported ? ", import" : ""})`);
  e.finalName = reason ? e.name + suffix(e.owner) : e.name;
  if (!reason) taken.set(e.name, e);
}

// Package imports: every binding once, in the first file that has it.
const emitted = new Set();
let droppedRepeats = 0;
const importText = ({ st, bindings }) => {
  const fresh = bindings.filter((b) => !emitted.has(b.entity));
  droppedRepeats += bindings.length - fresh.length;
  for (const b of fresh) emitted.add(b.entity);
  if (bindings.length === 0 || (fresh.length === bindings.length && fresh.every((b) => b.entity.finalName === b.local))) return st.getText();
  const parts = [];
  for (const b of fresh.filter((x) => x.remote === "default" && ts.isImportClause(x.node))) parts.push(b.entity.finalName);
  for (const b of fresh.filter((x) => x.remote === "*")) parts.push(`* as ${b.entity.finalName}`);
  const named = fresh.filter((b) => ts.isImportSpecifier(b.node)).map((b) => (b.typeOnly ? "type " : "") + (b.remote === b.entity.finalName ? b.remote : `${b.remote} as ${b.entity.finalName}`));
  if (named.length) parts.push(`{ ${named.join(", ")} }`);
  return parts.length ? `import ${parts.join(", ")} from ${st.moduleSpecifier.getText()};` : "";
};

let merged = "";
let droppedProjectImports = 0;
const lineOwner = []; // merged line -> source file
for (const sf of sources) {
  const edits = references.filter((r) => r.sf === sf).map((r) => {
    const old = sf.text.slice(r.start, r.end);
    const name = r.entity.finalName;
    return { start: r.start, end: r.end, text: r.shorthand && old !== name ? `${old}: ${name}` : name };
  });
  for (const st of sf.statements.filter(ts.isImportDeclaration)) {
    const kept = packageImports.find((p) => p.st === st);
    if (!kept) droppedProjectImports++;
    edits.push({ start: st.getStart(sf), end: st.end, text: kept ? importText(kept) : "" });
  }
  const shebang = /^#!.*/.exec(sf.text);
  if (shebang) edits.push({ start: 0, end: shebang[0].length, text: "" });
  edits.sort((a, b) => b.start - a.start);
  let text = sf.text;
  for (const e of edits) text = text.slice(0, e.start) + e.text + text.slice(e.end);
  const chunk = `// ---- ${rel(sf)} ----\n${text}\n`;
  for (let i = 0; i < chunk.split("\n").length - 1; i++) lineOwner.push(rel(sf));
  merged += chunk;
}
fs.mkdirSync(path.dirname(path.resolve(outFile)), { recursive: true });
fs.writeFileSync(outFile, merged);

// The packages are not installed, so errors about missing modules exist before the
// merge as well. An error message that is new afterwards would mean a lost name.
const after = ts.createProgram([path.resolve(outFile)], options);
const errorsOf = (p) => ts.getPreEmitDiagnostics(p).filter((d) => d.category === ts.DiagnosticCategory.Error).map((d) => `TS${d.code} ${ts.flattenDiagnosticMessageText(d.messageText, " ")}`);
const before = new Set(errorsOf(program));
const errorsAfter = errorsOf(after);

// Reachability in the merged file.
const msf = after.getSourceFile(path.resolve(outFile));
const mc = after.getTypeChecker();
const nodes = new Map(); // symbol -> {name, kind, parts}
const line = (n) => msf.getLineAndCharacterOfPosition(n.getStart(msf)).line + 1;
const add = (nameNode, kind, part) => {
  const s = mc.getSymbolAtLocation(nameNode);
  if (!nodes.has(s)) nodes.set(s, { name: nameNode.text, kind, line: line(nameNode), file: lineOwner[line(nameNode) - 1], parts: [] });
  nodes.get(s).parts.push(part);
};
const addPattern = (name, kind, part) => ts.isIdentifier(name) ? add(name, kind, part) : name.elements.forEach((e) => e.name && addPattern(e.name, kind, part));
const roots = [];
for (const st of msf.statements) {
  if (ts.isImportDeclaration(st)) for (const b of bindingsOf(st)) add(b.node.name, "import", b.node);
  else if (ts.isVariableStatement(st)) for (const d of st.declarationList.declarations) addPattern(d.name, "variable", d);
  else if (ts.isFunctionDeclaration(st)) add(st.name, "function", st);
  else if (ts.isClassDeclaration(st)) add(st.name, "class", st);
  else if (ts.isInterfaceDeclaration(st)) add(st.name, "interface", st);
  else if (ts.isTypeAliasDeclaration(st)) add(st.name, "type", st);
  else if (ts.isEnumDeclaration(st)) add(st.name, "enum", st);
  else roots.push(st);
}
const mentions = (part) => {
  const out = new Set();
  const visit = (n) => {
    if (ts.isIdentifier(n)) {
      const s = ts.isShorthandPropertyAssignment(n.parent) && n.parent.name === n ? mc.getShorthandAssignmentValueSymbol(n.parent) : mc.getSymbolAtLocation(n);
      if (nodes.has(s)) out.add(s);
    }
    ts.forEachChild(n, visit);
  };
  visit(part);
  return out;
};
const edges = [];
for (const [s, n] of nodes) if (n.kind !== "import") for (const p of n.parts) for (const t of mentions(p)) if (t !== s) edges.push([s, t]);
const reached = new Set();
const queue = roots.flatMap((r) => [...mentions(r)]);
while (queue.length) {
  const s = queue.pop();
  if (reached.has(s)) continue;
  reached.add(s);
  for (const [from, to] of edges) if (from === s) queue.push(to);
}

console.log(JSON.stringify({
  files: files.length, lines: merged.split("\n").length,
  droppedProjectImports, packageImportStatements: packageImports.length, droppedRepeatedPackageBindings: droppedRepeats,
  movedReferences: references.filter((r) => r.foreign && !r.entity.imported).length, renamed,
  typeErrorsBefore: before.size, newTypeErrors: errorsAfter.filter((e) => !before.has(e)),
  roots: roots.map((r) => `line ${line(r)}, ${lineOwner[line(r) - 1]}: ${r.getText(msf).split("\n")[0]}`),
  declarations: [...nodes].map(([s, n]) => ({ name: n.name, kind: n.kind, line: n.line, file: n.file, reachable: reached.has(s) })),
  edges: edges.map(([a, b]) => [nodes.get(a).name, nodes.get(b).name]),
}, null, 1));
