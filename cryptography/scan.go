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
// The scanner reads syntax only: it does not compile the program or follow
// values across functions, and it sees only the official packages, not
// other libraries or hand-written cryptography. Group turns findings into
// assets and CBOM writes them as a CycloneDX cryptography bill of materials.
package cryptography

import (
	"fmt"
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
	// Status is the most severe status of the notices: "broken",
	// "insecure", "deprecated" or empty.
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

// ScanSource scans the source of one Go file; path is used in the
// findings. It returns an error when the source is not valid Go.
func (s *Scanner) ScanSource(path string, src []byte) ([]Finding, error) {
	fset := token.NewFileSet()
	// Object resolution links identifiers to their declarations in the
	// file, which the scanner follows to find arguments.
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

	consumed  bool // an argument of another site, reported as part of it
	resolving bool
	resolved  *Properties
	bits      int // key size, for a block cipher passed to a mode
}

type fileScan struct {
	cat      *Catalog
	fset     *token.FileSet
	path     string
	imports  map[string]string // local package name -> import path
	sites    map[*ast.SelectorExpr]*site
	order    []*site
	findings []Finding
}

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
			// crypto.Hash.New); a dot import hides which identifier is
			// used. Either way the package is in the program.
			if pkg.Default != nil {
				fs.add(fs.props(pkg.Default, nil), imp.Pos(), path)
			}
			continue
		}
		fs.imports[local] = path
	}
	if len(fs.imports) == 0 {
		return fs.sorted()
	}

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
	// arguments as consumed, whatever their order in the file.
	for _, st := range fs.order {
		fs.resolve(st)
	}
	for _, st := range fs.order {
		if !st.consumed {
			fs.add(*st.resolved, st.sel.Pos(), st.importPath+"."+st.name)
		}
	}
	return fs.sorted()
}

func (fs *fileScan) add(p Properties, pos token.Pos, symbol string) {
	position := fs.fset.Position(pos)
	fs.findings = append(fs.findings, Finding{
		Properties: p,
		Occurrence: Occurrence{Path: fs.path, Line: position.Line, Column: position.Column, Symbol: symbol},
	})
}

func (fs *fileScan) sorted() []Finding {
	sort.SliceStable(fs.findings, func(i, j int) bool {
		a, b := fs.findings[i], fs.findings[j]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	return fs.findings
}

// packageOf returns the import path an identifier names, when it is the
// name of an imported catalogued package and not a local variable.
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
// type arguments (hkdf.Key[func() hash.Hash]).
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

// fieldSpec returns the Spec of a reported struct field of a package the
// file imports: typeName is empty when the type is not known.
func (fs *fileScan) fieldSpec(importPath, typeName, field string) (*Spec, string) {
	check := func(path string) (*Spec, string) {
		pkg := fs.cat.Packages[path]
		if pkg == nil {
			return nil, ""
		}
		for key, spec := range pkg.Fields {
			t, f, _ := strings.Cut(key, ".")
			if f == field && (typeName == "" || t == typeName) {
				return spec, path + "." + key
			}
		}
		return nil, ""
	}
	if importPath != "" {
		return check(importPath)
	}
	for _, path := range sortedValues(fs.imports) {
		if spec, symbol := check(path); spec != nil {
			return spec, symbol
		}
	}
	return nil, ""
}

func sortedValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func matches(value ast.Expr, when string) bool {
	if when == "" {
		return true
	}
	id, ok := value.(*ast.Ident)
	return ok && id.Name == when
}

// compositeFields reports fields set in a literal of a catalogued type,
// such as tls.Config{InsecureSkipVerify: true}.
func (fs *fileScan) compositeFields(lit *ast.CompositeLit) {
	sel, ok := lit.Type.(*ast.SelectorExpr)
	if !ok {
		return
	}
	path := fs.packageOf(sel.X)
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
		if spec, symbol := fs.fieldSpec(path, sel.Sel.Name, key.Name); spec != nil && matches(kv.Value, spec.When) {
			fs.add(fs.props(spec, nil), kv.Key.Pos(), symbol)
		}
	}
}

// assignedFields reports fields assigned outside a literal, such as
// config.InsecureSkipVerify = true, in a file that imports the package
// that defines the field.
func (fs *fileScan) assignedFields(as *ast.AssignStmt) {
	if as.Tok != token.ASSIGN || len(as.Lhs) != len(as.Rhs) {
		return
	}
	for i, lhs := range as.Lhs {
		sel, ok := lhs.(*ast.SelectorExpr)
		if !ok || fs.packageOf(sel.X) != "" {
			continue
		}
		if spec, symbol := fs.fieldSpec("", "", sel.Sel.Name); spec != nil && matches(as.Rhs[i], spec.When) {
			fs.add(fs.props(spec, nil), sel.Sel.Pos(), symbol)
		}
	}
}

// argument values found for a site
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
	if a := arg("bits"); a != nil {
		if n, ok := intValue(a, 0); ok && allowed(n) {
			v.bits = n
		}
	}
	if a := arg("keyBytes"); a != nil {
		if n, ok := byteLen(a, 0); ok && allowed(8*n) {
			v.bits = 8 * n
		}
	}
	if a := arg("hash"); a != nil {
		if t := fs.siteOf(a, 0); t != nil && (t.spec.Primitive == "hash" || t.spec.Primitive == "xof") {
			v.hash = fs.resolve(t)
			t.consumed = true
		}
	}
	if a := arg("curve"); a != nil {
		if t := fs.siteOf(a, 0); t != nil && t.spec.Curve != "" && !strings.Contains(t.spec.Curve, "{") {
			v.curve = t.spec.Curve
			t.consumed = true
		}
	}
	if a := arg("block"); a != nil {
		if t := fs.siteOf(a, 0); t != nil && t.spec.Primitive == "block-cipher" && t != st {
			v.block = fs.resolve(t)
			v.bits = t.bits
			t.consumed = true
		}
	}
	if a := arg("variant"); a != nil {
		if t := fs.siteOf(a, 0); t != nil && t.importPath == st.importPath && t != st {
			v.variant = fs.resolve(t)
			t.consumed = true
		}
	}
	p := fs.props(spec, &v)
	st.bits = v.bits
	st.resolved = &p
	return st.resolved
}

// props fills in a Spec with the argument values (v may be nil).
func (fs *fileScan) props(spec *Spec, v *argValues) Properties {
	if v == nil {
		v = &argValues{}
	}
	if v.variant != nil {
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
		assetType = "algorithm"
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

const maxDepth = 6

// siteOf returns the site an expression comes from: the expression itself
// (sha256.New, sha256.New(), crypto.SHA256.New()), a function literal that
// returns one, or a variable or constant declared from one in the file.
func (fs *fileScan) siteOf(e ast.Expr, depth int) *site {
	if depth > maxDepth || e == nil {
		return nil
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return fs.siteOf(x.X, depth+1)
	case *ast.CallExpr:
		if sel := selectorOf(x.Fun); sel != nil {
			if st := fs.sites[sel]; st != nil {
				return st
			}
			return fs.siteOf(sel.X, depth+1)
		}
	case *ast.SelectorExpr:
		if st := fs.sites[x]; st != nil {
			return st
		}
		return fs.siteOf(x.X, depth+1)
	case *ast.Ident:
		return fs.siteOf(definition(x), depth+1)
	case *ast.FuncLit:
		if x.Body != nil && len(x.Body.List) == 1 {
			if ret, ok := x.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
				return fs.siteOf(ret.Results[0], depth+1)
			}
		}
	}
	return nil
}

// definition returns the expression a local variable or constant is
// declared or first assigned with, or nil.
func definition(id *ast.Ident) ast.Expr {
	if id.Obj == nil {
		return nil
	}
	switch d := id.Obj.Decl.(type) {
	case *ast.AssignStmt:
		return pick(d.Lhs, d.Rhs, id)
	case *ast.ValueSpec:
		lhs := make([]ast.Expr, len(d.Names))
		for i, n := range d.Names {
			lhs[i] = n
		}
		return pick(lhs, d.Values, id)
	}
	return nil
}

func pick(lhs, rhs []ast.Expr, id *ast.Ident) ast.Expr {
	for i, l := range lhs {
		if li, ok := l.(*ast.Ident); ok && li.Name == id.Name {
			switch {
			case len(rhs) == len(lhs):
				return rhs[i]
			case len(rhs) == 1:
				return rhs[0] // block, err := aes.NewCipher(key)
			}
		}
	}
	return nil
}

// intValue evaluates an integer constant expression written in the file.
func intValue(e ast.Expr, depth int) (int, bool) {
	if depth > maxDepth {
		return 0, false
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.INT {
			return 0, false
		}
		n, err := strconv.ParseInt(strings.ReplaceAll(x.Value, "_", ""), 0, 64)
		return int(n), err == nil
	case *ast.ParenExpr:
		return intValue(x.X, depth+1)
	case *ast.Ident:
		if d := definition(x); d != nil {
			return intValue(d, depth+1)
		}
	case *ast.BinaryExpr:
		a, ok1 := intValue(x.X, depth+1)
		b, ok2 := intValue(x.Y, depth+1)
		if !ok1 || !ok2 {
			return 0, false
		}
		switch x.Op {
		case token.ADD:
			return a + b, true
		case token.SUB:
			return a - b, true
		case token.MUL:
			return a * b, true
		case token.QUO:
			if b != 0 {
				return a / b, true
			}
		case token.SHL:
			if b >= 0 && b < 31 {
				return a << uint(b), true
			}
		}
	case *ast.CallExpr:
		// A conversion such as int(2048).
		if id, ok := x.Fun.(*ast.Ident); ok && id.Obj == nil && len(x.Args) == 1 {
			switch id.Name {
			case "int", "int32", "int64", "uint", "uint32", "uint64":
				return intValue(x.Args[0], depth+1)
			}
		}
	}
	return 0, false
}

// byteLen returns the length of a byte slice or array written in the file:
// make([]byte, 32), []byte("..."), [32]byte{}, var key [32]byte, key[:16].
func byteLen(e ast.Expr, depth int) (int, bool) {
	if depth > maxDepth {
		return 0, false
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return byteLen(x.X, depth+1)
	case *ast.Ident:
		if x.Obj == nil {
			return 0, false
		}
		if vs, ok := x.Obj.Decl.(*ast.ValueSpec); ok && len(vs.Values) == 0 {
			if at, ok := vs.Type.(*ast.ArrayType); ok && at.Len != nil {
				return intValue(at.Len, depth+1)
			}
			return 0, false
		}
		if d := definition(x); d != nil {
			return byteLen(d, depth+1)
		}
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "make" && id.Obj == nil && len(x.Args) >= 2 {
			return intValue(x.Args[1], depth+1)
		}
		if _, ok := x.Fun.(*ast.ArrayType); ok && len(x.Args) == 1 {
			if lit, ok := x.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					return len(s), true
				}
			}
		}
	case *ast.CompositeLit:
		if at, ok := x.Type.(*ast.ArrayType); ok {
			if at.Len != nil {
				if _, ellipsis := at.Len.(*ast.Ellipsis); !ellipsis {
					return intValue(at.Len, depth+1)
				}
			}
			for _, elt := range x.Elts {
				if _, ok := elt.(*ast.KeyValueExpr); ok {
					return 0, false
				}
			}
			return len(x.Elts), true
		}
	case *ast.SliceExpr:
		low := 0
		if x.Low != nil {
			n, ok := intValue(x.Low, depth+1)
			if !ok {
				return 0, false
			}
			low = n
		}
		if x.High != nil {
			high, ok := intValue(x.High, depth+1)
			if !ok {
				return 0, false
			}
			return high - low, true
		}
		n, ok := byteLen(x.X, depth+1)
		return n - low, ok
	}
	return 0, false
}

// Asset is an algorithm or protocol with every place it is used.
type Asset struct {
	Properties
	Occurrences []Occurrence `json:"occurrences"`
}

// Group merges findings that describe the same algorithm or protocol into
// assets. Findings that differ only in the functions they perform (encrypt
// and decrypt, say) are one asset; findings with different notices are not.
func Group(findings []Finding) []Asset {
	index := map[string]int{}
	var assets []Asset
	for _, f := range findings {
		k := key(f.Properties)
		i, ok := index[k]
		if !ok {
			i = len(assets)
			index[k] = i
			p := f.Properties
			p.Functions = append([]string(nil), p.Functions...)
			assets = append(assets, Asset{Properties: p})
		}
		a := &assets[i]
		a.Functions = union(a.Functions, f.Functions)
		a.Occurrences = append(a.Occurrences, f.Occurrence)
	}
	sort.SliceStable(assets, func(i, j int) bool {
		a, b := assets[i], assets[j]
		if a.AssetType != b.AssetType {
			return a.AssetType < b.AssetType
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return key(a.Properties) < key(b.Properties)
	})
	for i := range assets {
		occ := assets[i].Occurrences
		sort.SliceStable(occ, func(x, y int) bool {
			if occ[x].Path != occ[y].Path {
				return occ[x].Path < occ[y].Path
			}
			if occ[x].Line != occ[y].Line {
				return occ[x].Line < occ[y].Line
			}
			return occ[x].Column < occ[y].Column
		})
	}
	return assets
}

// key identifies an asset: everything but the functions.
func key(p Properties) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s|%s|%s|%s|%s|%s|%s|%s|%s", p.AssetType, p.Name, p.Family, p.Primitive, p.Mode, p.Padding, p.Curve, p.Param, p.Identifier, p.Quantum)
	if p.NISTQuantumLevel != nil {
		fmt.Fprintf(&b, "|L%d", *p.NISTQuantumLevel)
	}
	if pr := p.Protocol; pr != nil {
		fmt.Fprintf(&b, "|%s|%s|%s", pr.Type, pr.Version, strings.Join(pr.Versions, ","))
		if cs := pr.CipherSuite; cs != nil {
			fmt.Fprintf(&b, "|%s", cs.Name)
		}
	}
	for _, n := range p.Notices {
		fmt.Fprintf(&b, "|%s:%s:%s", n.Status, n.Source, n.Text)
	}
	return b.String()
}
