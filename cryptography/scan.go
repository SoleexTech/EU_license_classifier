// Copyright 2026 Soleex BV
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package cryptography finds the cryptography a Go program uses: which
// algorithms and protocols, with which parameters, and what the Go
// documentation says about their security.
//
// It reads Go source files and looks for the identifiers of the official
// cryptography packages, the standard library's crypto/... and
// golang.org/x/crypto/..., such as aes.NewCipher, cipher.NewGCM,
// rsa.GenerateKey or tls.VersionTLS10. A catalogue generated from the
// documentation of those packages (see Catalog) says what each identifier
// names. Where the arguments of a call are written in the same file, the
// scanner fills in the parameters: the key size of rsa.GenerateKey(r, 2048),
// the curve of ecdsa.GenerateKey(elliptic.P256(), r), the hash of
// hmac.New(sha256.New, key), and the block cipher and key size behind
// cipher.NewGCM(block). So
//
//	key := make([]byte, 32)
//	block, _ := aes.NewCipher(key)
//	aead, _ := cipher.NewGCM(block)
//
// is reported as one use of AES-256-GCM.
//
// The scanner reads syntax only, one file at a time, and has no type
// information. It follows a value to its declaration in the same file. It
// does not follow a value through a function call, a parameter or a struct
// field, and it gives up on a variable that is assigned again. It sees only
// the official packages, not other libraries or hand-written cryptography.
// Group turns findings into assets and CBOM writes them as a CycloneDX
// cryptography bill of materials.
//
// The package is laid out by task: scan.go finds the uses, values.go reads
// the values a file shows, catalog.go holds the catalogue, asset.go groups
// findings into assets and cbom.go writes the bill of materials.
package cryptography

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Properties describe an algorithm or protocol as found in the code. The
// fields mean what they mean in Spec, with the placeholders filled in or
// removed.
type Properties struct {
	Name             string    `json:"name"`
	AssetType        string    `json:"assetType"`
	Family           string    `json:"family,omitempty"`
	Primitive        string    `json:"primitive,omitempty"`
	Mode             string    `json:"mode,omitempty"`
	Padding          string    `json:"padding,omitempty"`
	Functions        []string  `json:"functions,omitempty"`
	Curve            string    `json:"curve,omitempty"`
	Param            string    `json:"param,omitempty"`
	Identifier       string    `json:"identifier,omitempty"`
	Protocol         *Protocol `json:"protocol,omitempty"`
	Quantum          string    `json:"quantum,omitempty"`
	NISTQuantumLevel *int      `json:"nistQuantumSecurityLevel,omitempty"`
	// Status is the most severe status of the notices (see Statuses), or
	// empty when there is none. Empty is not a statement that the algorithm
	// is safe: the Go documentation simply says nothing against it.
	Status  string   `json:"status,omitempty"`
	Notices []Notice `json:"notices,omitempty"`
}

// Occurrence is where an algorithm or protocol is used.
type Occurrence struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	// Symbol is the identifier found, such as "crypto/cipher.NewGCM";
	// for an import that names no identifier ("_" or "."), the import
	// path.
	Symbol string `json:"symbol"`
}

// Before reports whether o comes before p in a report: by path, then by
// line, then by column. Every sorted list of findings and occurrences uses
// this order.
func (o Occurrence) Before(p Occurrence) bool {
	if o.Path != p.Path {
		return o.Path < p.Path
	}
	if o.Line != p.Line {
		return o.Line < p.Line
	}
	return o.Column < p.Column
}

// Finding is one use of an algorithm or protocol.
type Finding struct {
	Properties
	Occurrence
}

// Scanner finds cryptography in Go source files.
type Scanner struct {
	cat *Catalog
}

// New returns a Scanner that uses the embedded catalogue.
func New() (*Scanner, error) {
	c, err := LoadCatalog()
	if err != nil {
		return nil, err
	}
	return &Scanner{cat: c}, nil
}

// Catalog returns the catalogue the scanner uses.
func (s *Scanner) Catalog() *Catalog { return s.cat }

// ScanFile reads and scans one Go source file.
func (s *Scanner) ScanFile(path string) ([]Finding, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return s.ScanSource(path, src)
}

// ScanSource scans the source of one Go file; path is used in the findings
// and in the error. It returns an error when the source is not valid Go for
// the Go release this package was built with; nothing of the file is
// reported then.
func (s *Scanner) ScanSource(path string, src []byte) ([]Finding, error) {
	fset := token.NewFileSet()
	// Mode 0 keeps the parser's object resolution on. The scanner needs it
	// twice: packageOf takes a name for a package only when the file does
	// not declare it (Ident.Obj is nil), and locals follows Ident.Obj to
	// the declaration of a variable or constant. Do not add
	// parser.SkipObjectResolution.
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	fs := &fileScan{
		cat:     s.cat,
		fset:    fset,
		path:    path,
		imports: map[string]string{},
		sites:   map[*ast.SelectorExpr]*site{},
		passed:  map[*ast.Ident]bool{},
		passes:  map[*ast.Object]int{},
	}
	return fs.scan(f), nil
}

// A site is a use of a catalogued identifier.
type site struct {
	sel        *ast.SelectorExpr
	call       *ast.CallExpr // the call, when the identifier is called
	importPath string
	name       string
	spec       *Spec

	// argument: the site is an argument of another site. via lists the
	// identifiers that lead from those calls to this site, when it is
	// passed in a variable. See folded.
	argument bool
	via      []*ast.Ident

	resolving bool // resolve is running: guards against a cycle
	resolved  *Properties
	bits      int // key size, for a block cipher passed to a mode
}

// fileScan is the scan of one file.
type fileScan struct {
	cat     *Catalog
	fset    *token.FileSet
	path    string
	imports map[string]string // local package name -> import path
	vars    *locals
	sites   map[*ast.SelectorExpr]*site
	order   []*site // the sites in the order of the file
	// passed holds the identifiers through which a site was found as an
	// argument, and passes counts them for each variable.
	passed   map[*ast.Ident]bool
	passes   map[*ast.Object]int
	findings []Finding
}

// scan works in three steps, in this order: it collects the sites (the uses
// of catalogued identifiers) and the reported fields, it resolves every site
// from its arguments, and it reports the sites that are not folded into
// another one.
func (fs *fileScan) scan(f *ast.File) []Finding {
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		pkg := fs.cat.Packages[path]
		if pkg == nil {
			continue
		}
		local := pkg.Name
		if imp.Name != nil {
			local = imp.Name.Name
		}
		if local == "_" || local == "." {
			// A blank import registers the package (a hash, for
			// crypto.Hash.New). A dot import brings the identifiers in
			// without the package name, and the scanner cannot tell them
			// from local names. Both are reported once, at the import, as
			// the package's default. Limits: the uses are not reported
			// one by one, the default can name the wrong variant (Sum224
			// is SHA-224, not SHA-256), and a package without a default
			// (crypto, crypto/cipher, crypto/x509) is not reported at all.
			if pkg.Default != nil {
				fs.add(fs.props(pkg.Default, nil), imp.Pos(), path)
			}
			continue
		}
		fs.imports[local] = path
	}
	if len(fs.imports) == 0 {
		// Nothing below can match. This also skips the fields assigned in
		// a file that does not import their package (see assignedFields).
		return fs.sorted()
	}
	fs.vars = newLocals(f)

	// ast.Inspect visits a call before the expression it calls, so
	// calls[n] is already set when the selector n is reached. The code
	// below depends on that order.
	calls := map[*ast.SelectorExpr]*ast.CallExpr{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if sel := selectorOf(n.Fun); sel != nil {
				calls[sel] = n
			}
		case *ast.SelectorExpr:
			fs.addSite(n, calls[n])
		case *ast.CompositeLit:
			fs.compositeFields(n)
		case *ast.AssignStmt:
			fs.assignedFields(n)
		}
		return true
	})
	// Resolve every site first: resolving a site marks the sites in its
	// arguments, whatever their order in the file, and folded needs all
	// the marks.
	for _, st := range fs.order {
		fs.resolve(st)
	}
	for _, st := range fs.order {
		if !fs.folded(st) {
			fs.add(*st.resolved, st.sel.Pos(), st.importPath+"."+st.name)
		}
	}
	return fs.sorted()
}

// add records a finding at pos.
func (fs *fileScan) add(p Properties, pos token.Pos, symbol string) {
	// PositionFor with false ignores //line comments: Path is the file that
	// was read, so the line must be a line of that file, also in generated
	// code.
	position := fs.fset.PositionFor(pos, false)
	fs.findings = append(fs.findings, Finding{
		Properties: p,
		Occurrence: Occurrence{Path: fs.path, Line: position.Line, Column: position.Column, Symbol: symbol},
	})
}

// sorted returns the findings in the order of the file.
func (fs *fileScan) sorted() []Finding {
	sort.SliceStable(fs.findings, func(i, j int) bool {
		return fs.findings[i].Occurrence.Before(fs.findings[j].Occurrence)
	})
	return fs.findings
}

// packageOf returns the import path an identifier names, when it is the
// name of an imported catalogued package and not a local variable. A name
// the file declares has an Obj; a package name has none.
func (fs *fileScan) packageOf(e ast.Expr) string {
	id, ok := e.(*ast.Ident)
	if !ok || id.Obj != nil {
		return ""
	}
	return fs.imports[id.Name]
}

func (fs *fileScan) addSite(sel *ast.SelectorExpr, call *ast.CallExpr) {
	path := fs.packageOf(sel.X)
	if path == "" {
		return
	}
	spec, ok := fs.cat.Lookup(path, sel.Sel.Name)
	if !ok {
		return
	}
	st := &site{sel: sel, call: call, importPath: path, name: sel.Sel.Name, spec: spec}
	fs.sites[sel] = st
	fs.order = append(fs.order, st)
}

// selectorOf returns the selector a call calls, through parentheses and
// type arguments (hkdf.Key[func() hash.Hash]). An index is read as a type
// argument: the scanner cannot tell pkg.F[T](x) from pkg.Table[i](x).
func selectorOf(e ast.Expr) *ast.SelectorExpr {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.SelectorExpr:
			return x
		default:
			return nil
		}
	}
}

// fieldSpec returns the Spec of a reported struct field and its symbol, such
// as "crypto/tls.Config.InsecureSkipVerify". With an empty importPath the
// type is not known: it tries every catalogued package the file imports, in
// the order of their import paths, and the field name alone decides.
func (fs *fileScan) fieldSpec(importPath, typeName, field string) (*Spec, string) {
	if importPath != "" {
		return fs.cat.Field(importPath, typeName, field)
	}
	paths := make([]string, 0, len(fs.imports))
	for _, path := range fs.imports {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		if spec, symbol := fs.cat.Field(path, "", field); spec != nil {
			return spec, symbol
		}
	}
	return nil, ""
}

// matches reports whether a field is set to the value the Spec asks for.
// It reads the text only: the identifier true matches "true", in parentheses
// or not, and so does a constant declared in the file with that value.
//
// Security-relevant: a value the file does not fix (a variable, a parameter,
// a function call, a constant of another file) does not match, although it
// may be true when the program runs. Such a setting is not reported.
func (fs *fileScan) matches(value ast.Expr, when string, depth int) bool {
	if when == "" {
		return true
	}
	if depth > maxDepth {
		return false
	}
	id, ok := unparen(value).(*ast.Ident)
	switch {
	case !ok:
		return false
	case id.Obj == nil:
		return id.Name == when
	case id.Obj.Kind == ast.Con:
		return fs.matches(fs.vars.definition(id), when, depth+1)
	}
	return false
}

// compositeFields reports fields set in a literal of a catalogued type, such
// as tls.Config{InsecureSkipVerify: true}. A literal written without its
// type, inside a slice, array or map of the type ([]*tls.Config{{...}}), is
// reached from the literal around it.
func (fs *fileScan) compositeFields(lit *ast.CompositeLit) {
	if lit.Type != nil {
		fs.literalFields(lit, lit.Type)
	}
}

// literalFields reports the fields set in lit, a literal of type typ.
func (fs *fileScan) literalFields(lit *ast.CompositeLit, typ ast.Expr) {
	// element handles an element whose type the literal around it gives.
	// An element that names its own type is visited by ast.Inspect.
	element := func(e, typ ast.Expr) {
		if inner, ok := e.(*ast.CompositeLit); ok && inner.Type == nil {
			fs.literalFields(inner, typ)
		}
	}
	typ = unparen(typ)
	// In []*T{{...}} the element {...} stands for &T{...}.
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = unparen(star.X)
	}
	switch t := typ.(type) {
	case *ast.ArrayType:
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				elt = kv.Value // [...]T{0: {...}}
			}
			element(elt, t.Elt)
		}
	case *ast.MapType:
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				element(kv.Key, t.Key)
				element(kv.Value, t.Value)
			}
		}
	case *ast.SelectorExpr:
		path := fs.packageOf(t.X)
		if path == "" {
			return
		}
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			if spec, symbol := fs.fieldSpec(path, t.Sel.Name, key.Name); spec != nil && fs.matches(kv.Value, spec.When, 0) {
				fs.add(fs.props(spec, nil), kv.Key.Pos(), symbol)
			}
		}
	}
}

// assignedFields reports fields assigned outside a literal, such as
// config.InsecureSkipVerify = true.
//
// The scanner has no types. When the declaration of config is in the file
// and shows its type (a parameter, var config tls.Config,
// config := &tls.Config{...}, new(tls.Config)), the field is reported only
// if that type is the catalogued one. Otherwise it goes by the field name
// alone, in a file that imports the package that defines the field. Two
// limits follow. A field of that name in a value whose type the file does
// not show (the result of a call, a field of another struct) is reported
// even when it belongs to the program's own type. And the assignment is
// missed in a file that does not import the package
// (t.TLSClientConfig.InsecureSkipVerify = true with only net/http).
func (fs *fileScan) assignedFields(as *ast.AssignStmt) {
	if as.Tok != token.ASSIGN || len(as.Lhs) != len(as.Rhs) {
		return
	}
	for i, lhs := range as.Lhs {
		sel, ok := lhs.(*ast.SelectorExpr)
		if !ok || fs.packageOf(sel.X) != "" {
			continue
		}
		path, typeName, known := fs.declaredType(sel.X)
		if known && path == "" {
			continue // a type of the program, or of a package that is not catalogued
		}
		if spec, symbol := fs.fieldSpec(path, typeName, sel.Sel.Name); spec != nil && fs.matches(as.Rhs[i], spec.When, 0) {
			fs.add(fs.props(spec, nil), sel.Sel.Pos(), symbol)
		}
	}
}

// declaredType returns the type of a variable, when its declaration in the
// file shows it: known is false for anything else. importPath and typeName
// name the catalogued type that the variable is, points to, is declared
// from or embeds; importPath is empty when it is another type.
func (fs *fileScan) declaredType(e ast.Expr) (importPath, typeName string, known bool) {
	id, ok := unparen(e).(*ast.Ident)
	if !ok || id.Obj == nil || id.Obj.Kind != ast.Var {
		return "", "", false
	}
	var typ ast.Expr
	switch d := id.Obj.Decl.(type) {
	case *ast.Field: // a parameter, a result or a receiver
		typ = d.Type
	case *ast.ValueSpec:
		if typ = d.Type; typ == nil {
			typ = literalType(declared(id))
		}
	case *ast.AssignStmt:
		typ = literalType(declared(id))
	}
	if typ == nil {
		return "", "", false
	}
	importPath, typeName = fs.cataloguedType(typ, 0)
	return importPath, typeName, true
}

// literalType returns the type an expression shows: T in T{...}, &T{...}
// and new(T). It returns nil for any other expression.
func literalType(e ast.Expr) ast.Expr {
	e = unparen(e)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = unparen(u.X)
	}
	switch x := e.(type) {
	case *ast.CompositeLit:
		return x.Type
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "new" && id.Obj == nil && len(x.Args) == 1 {
			return x.Args[0]
		}
	}
	return nil
}

// cataloguedType returns the catalogued type behind a type expression: the
// type itself (tls.Config), a pointer to it, a type the file declares from
// it (type config tls.Config, or an alias), or a struct of the file that
// embeds it. It returns empty strings for any other type. A type name that
// the file does not declare is taken for another type of the program.
func (fs *fileScan) cataloguedType(typ ast.Expr, depth int) (importPath, typeName string) {
	if depth > maxDepth {
		return "", ""
	}
	typ = unparen(typ)
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = unparen(star.X)
	}
	switch t := typ.(type) {
	case *ast.SelectorExpr:
		if path := fs.packageOf(t.X); path != "" {
			return path, t.Sel.Name
		}
	case *ast.Ident:
		if t.Obj != nil && t.Obj.Kind == ast.Typ {
			if ts, ok := t.Obj.Decl.(*ast.TypeSpec); ok {
				return fs.cataloguedType(ts.Type, depth+1)
			}
		}
	case *ast.StructType:
		if t.Fields == nil {
			break
		}
		for _, f := range t.Fields.List {
			if len(f.Names) > 0 {
				continue
			}
			if path, name := fs.cataloguedType(f.Type, depth+1); path != "" {
				return path, name
			}
		}
	}
	return "", ""
}

// argValues are the values found in the arguments of a site.
type argValues struct {
	bits    int
	hash    *Properties
	curve   string
	block   *Properties
	variant *Properties
}

// resolve fills in a site's Properties from its arguments.
func (fs *fileScan) resolve(st *site) *Properties {
	if st.resolved != nil {
		return st.resolved
	}
	if st.resolving { // a cycle through declarations
		p := fs.props(st.spec, nil)
		return &p
	}
	st.resolving = true
	defer func() { st.resolving = false }()

	var v argValues
	spec := st.spec
	arg := func(kind string) ast.Expr {
		i, ok := spec.Args[kind]
		if !ok || st.call == nil || i >= len(st.call.Args) {
			return nil
		}
		return st.call.Args[i]
	}
	allowed := func(bits int) bool {
		if bits <= 0 {
			return false
		}
		if len(spec.Bits) == 0 {
			return true
		}
		for _, b := range spec.Bits {
			if b == bits {
				return true
			}
		}
		return false
	}
	// argument returns the site behind the argument of a kind, when it is
	// of the sort the Spec can use, and marks it as an argument. siteOf
	// guesses (see there), so accept must check what was found.
	argument := func(kind string, accept func(t *site) bool) *site {
		a := arg(kind)
		if a == nil {
			return nil
		}
		var via []*ast.Ident
		t := fs.siteOf(a, 0, &via)
		if t == nil || t == st || !accept(t) {
			return nil
		}
		fs.fold(t, via)
		return t
	}
	if a := arg("bits"); a != nil {
		if n, ok := fs.vars.intValue(a, 0); ok && allowed(n) {
			v.bits = n
		}
	}
	if a := arg("keyBytes"); a != nil {
		if n, ok := fs.vars.byteLen(a, 0); ok && allowed(8*n) {
			v.bits = 8 * n
		}
	}
	isHash := func(t *site) bool {
		return t.spec.Primitive == primitiveHash || t.spec.Primitive == primitiveXOF
	}
	if t := argument("hash", isHash); t != nil {
		v.hash = fs.resolve(t)
	}
	// A site whose own curve is still "{curve}" (ecdsa.GenerateKey, reached
	// through priv.Curve) does not say which curve it is.
	isCurve := func(t *site) bool {
		return t.spec.Curve != "" && !strings.Contains(t.spec.Curve, "{")
	}
	if t := argument("curve", isCurve); t != nil {
		v.curve = t.spec.Curve
	}
	// "block-cipher" is also the primitive of the modes without
	// authentication (CBC, CTR, CFB, OFB), so a mode passed as a block
	// would match. Go's types rule that out in code that compiles.
	isBlock := func(t *site) bool { return t.spec.Primitive == primitiveBlockCipher }
	if t := argument("block", isBlock); t != nil {
		v.block = fs.resolve(t)
		v.bits = t.bits // the key size resolve(t) found
	}
	// A variant is an identifier of the same package: dsa.L2048N256 for
	// dsa.GenerateParameters.
	samePackage := func(t *site) bool { return t.importPath == st.importPath }
	if t := argument("variant", samePackage); t != nil {
		v.variant = fs.resolve(t)
	}
	p := fs.props(spec, &v)
	st.bits = v.bits
	st.resolved = &p
	return st.resolved
}

// fold records that the site t is an argument of another site, found through
// the identifiers in via (none when t is written in the call itself).
func (fs *fileScan) fold(t *site, via []*ast.Ident) {
	t.argument = true
	for _, id := range via {
		if !fs.passed[id] {
			fs.passed[id] = true
			fs.passes[id.Obj]++
			t.via = append(t.via, id)
		}
	}
}

// folded reports whether a site is left out of the report because it is
// reported as part of the sites it is an argument of: the AES of
// aes.NewCipher is folded into the AES-256-GCM of cipher.NewGCM.
//
// Security-relevant: the notices of a folded site reach the report only when
// the other site's Spec lists the argument kind in Inherit. HMAC does not
// inherit, so sha1.New written in hmac.New(sha1.New, key) leaves no SHA-1
// finding, by design. A site held in a variable is therefore folded only
// when every use of that variable is such an argument. If the variable is
// also used in any other way (h := newHash(), block.BlockSize()), the site
// stays a finding of its own, with its notices.
func (fs *fileScan) folded(st *site) bool {
	if !st.argument {
		return false
	}
	for _, id := range st.via {
		if fs.passes[id.Obj] != fs.vars.references[id.Obj] {
			return false
		}
	}
	return true
}

// props fills in a Spec with the argument values (v may be nil).
func (fs *fileScan) props(spec *Spec, v *argValues) Properties {
	if v == nil {
		v = &argValues{}
	}
	if v.variant != nil {
		// A variant replaces the Spec. Only the functions and the notices
		// of the called identifier are added to it.
		p := *v.variant
		p.Functions = union(p.Functions, spec.Functions)
		p.Notices = sortNotices(append(append([]Notice(nil), p.Notices...), spec.Notices...))
		p.Status = worstStatus(p.Notices)
		return p
	}
	values := map[string]string{}
	if v.bits > 0 {
		values["{bits}"] = strconv.Itoa(v.bits)
	}
	if v.hash != nil {
		values["{hash}"] = v.hash.Name
	}
	if v.curve != "" {
		_, short, _ := strings.Cut(v.curve, "/")
		values["{curve}"] = short
	}
	blockFamily := ""
	if v.block != nil {
		values["{block}"] = v.block.Name
		blockFamily = v.block.Family
	}
	// fill replaces the placeholders in s. One without a value is removed
	// with the hyphen next to it: "AES-{bits}" becomes "AES" and
	// "{block}-GCM" becomes "GCM". own gives the values that differ for one
	// field: the family of the block instead of its name, the full
	// identifier of the curve instead of its short name.
	fill := func(s string, own map[string]string) string {
		for _, ph := range []string{"{bits}", "{hash}", "{curve}", "{block}"} {
			if !strings.Contains(s, ph) {
				continue
			}
			val, ok := own[ph]
			if !ok {
				val = values[ph]
			}
			if val == "" {
				s = strings.ReplaceAll(s, "-"+ph, "")
				s = strings.ReplaceAll(s, ph+"-", "")
				s = strings.ReplaceAll(s, ph, "")
				continue
			}
			s = strings.ReplaceAll(s, ph, val)
		}
		return s
	}
	assetType := spec.AssetType
	if assetType == "" {
		assetType = AssetAlgorithm
	}
	p := Properties{
		Name:             fill(spec.Name, nil),
		AssetType:        assetType,
		Family:           fill(spec.Family, map[string]string{"{block}": blockFamily}),
		Primitive:        spec.Primitive,
		Mode:             spec.Mode,
		Padding:          spec.Padding,
		Functions:        union(nil, spec.Functions),
		Curve:            fill(spec.Curve, map[string]string{"{curve}": v.curve}),
		Param:            fill(spec.Param, nil),
		Identifier:       spec.Identifier,
		Protocol:         spec.Protocol,
		Quantum:          spec.Quantum,
		NISTQuantumLevel: spec.NISTQuantumLevel,
	}
	// Security-relevant: this is the only place where the weakness of an
	// argument reaches the asset. Only "hash" and "block" are handled, and
	// the generator refuses any other kind in Inherit. A new kind must be
	// added in both places.
	notices := append([]Notice(nil), spec.Notices...)
	for _, kind := range spec.Inherit {
		switch {
		case kind == "hash" && v.hash != nil:
			notices = append(notices, v.hash.Notices...)
		case kind == "block" && v.block != nil:
			notices = append(notices, v.block.Notices...)
		}
	}
	p.Notices = sortNotices(notices)
	p.Status = worstStatus(p.Notices)
	return p
}

// union returns the sorted union of two lists.
func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range [][]string{a, b} {
		for _, s := range l {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	sort.Strings(out)
	return out
}

// siteOf returns the site an expression comes from: the expression itself
// (sha256.New, sha256.New(), crypto.SHA256.New()), a function literal that
// returns one, or a variable or constant declared from one in the file. It
// adds the identifiers of the variables it went through to via.
//
// A field or a method of such a value counts as the value itself. That is
// right for crypto.SHA256.New and a guess for anything else: the scanner has
// no types. Callers check that the site is of the kind they expect (a hash,
// a block cipher, a curve).
func (fs *fileScan) siteOf(e ast.Expr, depth int, via *[]*ast.Ident) *site {
	if depth > maxDepth || e == nil {
		return nil
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return fs.siteOf(x.X, depth+1, via)
	case *ast.CallExpr:
		if sel := selectorOf(x.Fun); sel != nil {
			if st := fs.sites[sel]; st != nil {
				return st
			}
			return fs.siteOf(sel.X, depth+1, via)
		}
	case *ast.SelectorExpr:
		if st := fs.sites[x]; st != nil {
			return st
		}
		return fs.siteOf(x.X, depth+1, via)
	case *ast.Ident:
		d := fs.vars.definition(x)
		if d == nil {
			return nil
		}
		*via = append(*via, x)
		return fs.siteOf(d, depth+1, via)
	case *ast.FuncLit:
		if x.Body != nil && len(x.Body.List) == 1 {
			if ret, ok := x.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
				return fs.siteOf(ret.Results[0], depth+1, via)
			}
		}
	}
	return nil
}
