package source

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// setting is a place that gives a variable its value: an assignment, a declaration, a step, or a loop that goes over something. The
// one with no node is what the variable has when its function starts.
type setting struct{ ast.Node }

// held is what a variable may hold at a point of a function: each setting whose value may still be there. One is true when only the
// time at which a function inside runs tells whether it is. It is nil where the function does not get.
type held map[setting]bool

func (h held) or(other held) held {
	if h == nil {
		return other
	}
	if other == nil {
		return h
	}
	both := maps.Clone(h)
	for each, isUnsure := range other {
		before, isThere := both[each]
		both[each] = isUnsure && (before || !isThere)
	}
	return both
}

// inOrder gives them as they are written.
func (h held) inOrder() []setting {
	at := func(each setting) token.Pos {
		if each.Node == nil {
			return token.NoPos
		}
		return each.Pos()
	}
	return slices.SortedFunc(maps.Keys(h), func(a, b setting) int { return cmp.Compare(at(a), at(b)) })
}

// reaching runs through a function to find which settings of a variable one place in it may see. An assignment takes the place of
// those before it, a branch counts for what comes after it unless it leaves, and what a loop does counts for its next turn too.
type reaching struct {
	*user
	// root is the body of the function that has the variable.
	root     *ast.BlockStmt
	variable *types.Var
	at       token.Pos
	// seen is what the place may see.
	seen held
	// jumps are the statements around the one that is run which a break or a continue may leave.
	jumps []*jump
	// loops are those around the one that is run.
	loops []ast.Node
	// before are the settings that may have run before the function that is run started, whose place its own take.
	before held
	// returned is what the variable holds where the function that is run inside returns.
	returned held
}

// jump is one of these, with its label. Of those with none, a break leaves the innermost loop or switch, and a continue the
// innermost loop.
type jump struct {
	label                 string
	takesBreak, takesNext bool
	broken, next          held
}

// settingsAt gives the settings of a variable that a place may see, in a declaration that has both. Where a goto leads to is not
// followed, so one that is only seen by it is left out.
func settingsAt(in *user, declaration ast.Node, variable *types.Var, at token.Pos) held {
	body := bodyWith(declaration, variable.Pos())
	if body == nil {
		return nil
	}
	r := &reaching{user: in, root: body, variable: variable, at: at}
	r.list(body.List, held{setting{}: false})
	return r.seen
}

// bodyWith is the body of the innermost function that has this position in it or in its signature.
func bodyWith(declaration ast.Node, at token.Pos) *ast.BlockStmt {
	var body *ast.BlockStmt
	ast.Inspect(declaration, func(node ast.Node) bool {
		if node == nil || at < node.Pos() || node.End() <= at {
			return false
		}
		switch node := node.(type) {
		case *ast.FuncDecl:
			body = node.Body
		case *ast.FuncLit:
			body = node.Body
		}
		return true
	})
	return body
}

func (r *reaching) isIt(expression ast.Expr) bool {
	name, ok := ast.Unparen(expression).(*ast.Ident)
	return ok && r.info.ObjectOf(name) == r.variable
}

// set gives the variable another value. What a function made since may set stays, as nothing tells when it runs.
func (r *reaching) set(by ast.Node, now held) held {
	if now == nil {
		return nil
	}
	after := held{setting{by}: false}
	for each, isUnsure := range now {
		if _, isEarlier := r.before[each]; isUnsure && !isEarlier && each.Node != by {
			after[each] = true
		}
	}
	return after
}

func (r *reaching) list(statements []ast.Stmt, now held) held {
	for _, each := range statements {
		now = r.run(each, "", now)
	}
	return now
}

// run gives what the variable may hold after a statement, by what it may hold before.
func (r *reaching) run(statement ast.Stmt, label string, now held) held {
	around := &jump{label: label}
	r.jumps = append(r.jumps, around)
	defer func() { r.jumps = r.jumps[:len(r.jumps)-1] }()
	switch statement := statement.(type) {
	case nil:
		return now
	case *ast.LabeledStmt:
		return r.run(statement.Stmt, statement.Label.Name, now)
	case *ast.BlockStmt:
		now = r.list(statement.List, now)
	case *ast.IfStmt:
		now = r.evaluate(r.run(statement.Init, "", now), statement.Cond)
		now = r.list(statement.Body.List, now).or(r.run(statement.Else, "", now))
	case *ast.SwitchStmt:
		around.takesBreak = true
		now = r.cases(statement.Body, r.evaluate(r.run(statement.Init, "", now), statement.Tag))
	case *ast.TypeSwitchStmt:
		around.takesBreak = true
		now = r.cases(statement.Body, r.run(statement.Assign, "", r.run(statement.Init, "", now)))
	case *ast.SelectStmt:
		around.takesBreak = true
		if now = r.cases(statement.Body, now); len(statement.Body.List) == 0 {
			return nil // it waits for nothing, without end
		}
	case *ast.ForStmt:
		around.takesBreak, around.takesNext = true, true
		now = r.run(statement.Init, "", now)
		now = r.loop(statement, now, statement.Cond != nil, func(now held) (entered, turned held) {
			entered = r.evaluate(now, statement.Cond)
			return entered, r.run(statement.Post, "", r.list(statement.Body.List, entered).or(around.next))
		})
	case *ast.RangeStmt:
		around.takesBreak, around.takesNext = true, true
		now = r.loop(statement, r.evaluate(now, statement.X), true, func(now held) (entered, turned held) {
			entered = now
			if r.isIt(statement.Key) || r.isIt(statement.Value) {
				entered = r.set(statement, now)
			}
			return now, r.list(statement.Body.List, entered).or(around.next)
		})
	default:
		return r.runSimple(statement, now)
	}
	return now.or(around.broken)
}

// loop runs its turns until one more of them gives the variable nothing else. After the last it holds what a turn starts with.
func (r *reaching) loop(statement ast.Stmt, now held, ends bool, turn func(now held) (entered, turned held)) held {
	r.loops = append(r.loops, statement)
	defer func() { r.loops = r.loops[:len(r.loops)-1] }()
	for {
		entered, turned := turn(now)
		next := now.or(turned)
		if maps.Equal(next, now) {
			if !ends {
				return nil
			}
			return entered
		}
		now = next
	}
}

// cases runs those of a switch or of a select, each from the same start.
func (r *reaching) cases(body *ast.BlockStmt, now held) held {
	var after, through held
	isWhole := false // one of them always runs
	for _, each := range body.List {
		start, statements := now, []ast.Stmt(nil)
		switch each := each.(type) {
		case *ast.CaseClause:
			isWhole = isWhole || each.List == nil
			for _, value := range each.List {
				start = r.evaluate(start, value)
			}
			statements = each.Body
		case *ast.CommClause:
			isWhole = true
			start, statements = r.run(each.Comm, "", start), each.Body
		}
		end := r.list(statements, start.or(through))
		through = nil
		if last := len(statements) - 1; last >= 0 {
			if branch, ok := statements[last].(*ast.BranchStmt); ok && branch.Tok == token.FALLTHROUGH {
				end, through = nil, end
			}
		}
		after = after.or(end)
	}
	if !isWhole {
		after = after.or(now)
	}
	return after
}

// runSimple is for the statements that have no other in them, but for those of the functions in their expressions.
func (r *reaching) runSimple(statement ast.Stmt, now held) held {
	switch statement := statement.(type) {
	case *ast.AssignStmt:
		now = r.evaluate(now, statement)
		for _, each := range statement.Lhs {
			if r.isIt(each) {
				return r.set(statement, now)
			}
		}
	case *ast.IncDecStmt:
		now = r.evaluate(now, statement)
		if r.isIt(statement.X) {
			return r.set(statement, now)
		}
	case *ast.DeclStmt:
		now = r.evaluate(now, statement)
		if group, ok := statement.Decl.(*ast.GenDecl); ok {
			for _, spec := range group.Specs {
				if of, ok := spec.(*ast.ValueSpec); ok && r.declares(of) {
					return r.set(of, now)
				}
			}
		}
	case *ast.ReturnStmt:
		r.returned = r.returned.or(r.evaluate(now, statement))
		return nil
	case *ast.BranchStmt:
		return r.jump(statement, now)
	case *ast.ExprStmt:
		now = r.evaluate(now, statement)
		if call, ok := ast.Unparen(statement.X).(*ast.CallExpr); ok && r.neverReturns(call) {
			return nil
		}
	default:
		return r.evaluate(now, statement)
	}
	return now
}

// endingCalls are the functions of the standard library after which Go goes on with nothing, as each says of itself, by their
// packages. One of the project that always ends with one of them is not known as such.
var endingCalls = map[string][]string{
	"log":     {"Fatal", "Fatalf", "Fatalln", "Panic", "Panicf", "Panicln"},
	"os":      {"Exit"},
	"runtime": {"Goexit"},
}

func (r *reaching) neverReturns(call *ast.CallExpr) bool {
	switch function := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return r.info.Uses[function] == types.Universe.Lookup("panic")
	case *ast.SelectorExpr:
		if name, ok := function.X.(*ast.Ident); ok {
			return slices.Contains(endingCalls[r.importNamed(name)], function.Sel.Name)
		}
	}
	return false
}

// importNamed is the import path that a name before a dot stands for, empty when it is of something else. Nothing declares the one
// of a package that was not read and whose import says no name; one of the standard library here has that of its path.
func (r *reaching) importNamed(name *ast.Ident) string {
	switch meaning := r.info.Uses[name].(type) {
	case *types.PkgName:
		return meaning.Imported().Path()
	case nil:
		if slices.ContainsFunc(r.imports, func(each *imported) bool { return each.name == "" && each.path == name.Name }) {
			return name.Name
		}
	}
	return ""
}

func (r *reaching) declares(spec *ast.ValueSpec) bool {
	for _, name := range spec.Names {
		if r.isIt(name) {
			return true
		}
	}
	return false
}

func (r *reaching) jump(statement *ast.BranchStmt, now held) held {
	for i := len(r.jumps) - 1; i >= 0; i-- {
		around := r.jumps[i]
		isNext := statement.Tok == token.CONTINUE
		isTaken := isNext && around.takesNext || statement.Tok == token.BREAK && around.takesBreak
		if statement.Label != nil {
			isTaken = around.label == statement.Label.Name
		}
		switch {
		case !isTaken:
			continue
		case isNext:
			around.next = around.next.or(now)
		case statement.Tok == token.BREAK:
			around.broken = around.broken.or(now)
		}
		break
	}
	if statement.Tok == token.FALLTHROUGH {
		return now
	}
	return nil
}

// evaluate looks for the place in what has no order of its own, and runs the functions that are written there: one that is called
// where it is written at once, and any other nobody knows when.
func (r *reaching) evaluate(now held, node ast.Node) held {
	if node == nil || now == nil {
		return now
	}
	called := map[ast.Expr]bool{}
	isAfter, isDeferred := false, false
	ast.Inspect(node, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.GoStmt:
			isAfter = true
		case *ast.DeferStmt:
			isAfter, isDeferred = true, true
		case *ast.CallExpr:
			called[ast.Unparen(node.Fun)] = !isAfter
			isAfter = false // which is of the first call, and not of those in its arguments
		case *ast.FuncLit:
			if called[node] {
				now = r.runInside(node, now)
			} else if later := r.runLater(node, now); !isDeferred { // what is set at the end of a function is after all of it
				now = later
			}
			return false
		case *ast.Ident:
			if node.Pos() == r.at {
				r.seen = r.seen.or(now)
			}
		}
		return true
	})
	return now
}

// runInside runs the body of a function, which no jump leaves for what is around it.
func (r *reaching) runInside(function *ast.FuncLit, now held) held {
	jumps, returned := r.jumps, r.returned
	r.jumps, r.returned = nil, nil
	defer func() { r.jumps, r.returned = jumps, returned }()
	return r.list(function.Body.List, now).or(r.returned)
}

// runLater is for a function that is kept, or that runs when another ends or beside it. It may see what is set after it too, and
// what it sets may be there from now on.
func (r *reaching) runLater(function *ast.FuncLit, now held) held {
	start := maps.Clone(now)
	for _, each := range r.settingsOutside(function) {
		start = start.or(held{each: true})
	}
	before := r.before
	r.before = start
	r.runInside(function, start)
	r.before = before
	for _, each := range r.settingsIn(function) {
		now = now.or(held{each: true})
	}
	return now
}

// settingsOutside are those that may run after a function is made: the ones that come after it, and those of a loop around it.
func (r *reaching) settingsOutside(function *ast.FuncLit) []setting {
	from := function.End()
	for _, loop := range r.loops {
		if r.variable.Pos() < loop.Pos() {
			from = min(from, loop.Pos())
		}
	}
	var found []setting
	for _, each := range r.settingsIn(r.root) {
		if each.Pos() >= from && (each.Pos() < function.Pos() || function.End() <= each.Pos()) {
			found = append(found, each)
		}
	}
	return found
}

// settingsIn are all those in a node.
func (r *reaching) settingsIn(node ast.Node) []setting {
	var found []setting
	ast.Inspect(node, func(node ast.Node) bool {
		isOne := false
		switch node := node.(type) {
		case *ast.AssignStmt:
			for _, each := range node.Lhs {
				isOne = isOne || r.isIt(each)
			}
		case *ast.IncDecStmt:
			isOne = r.isIt(node.X)
		case *ast.ValueSpec:
			isOne = r.declares(node)
		case *ast.RangeStmt:
			isOne = r.isIt(node.Key) || r.isIt(node.Value)
		}
		if isOne {
			found = append(found, setting{node})
		}
		return true
	})
	return found
}
