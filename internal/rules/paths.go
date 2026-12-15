package rules

import "golang.org/x/tools/go/ssa"

// pathCounter finds the counted calls that run after another counted call on one execution path, a call in a loop following itself.
//
// counted selects the calls being counted. inline returns the function an
// instruction runs in place, such as a same-package helper or a transaction
// callback, whose paths join the caller's at that instruction. A function
// entered again while it runs, through recursion, contributes no counted
// call, and results that depend on such an entry stay out of the memo.
// turns, when set, names the functions an instruction runs once for each of
// several items, as a loop would.
type pathCounter struct {
	counted func(ssa.CallInstruction) bool
	inline  func(ssa.Instruction) []*ssa.Function
	turns   func(ssa.Instruction, *ssa.Function) bool
	memo    map[pathEntry]bool
	busy    map[pathEntry]int
	low     int
	loops   int
	looping map[*ssa.BasicBlock]bool
	repeats map[ssa.CallInstruction]bool
}

// pathEntry is a function entered with or without a counted call behind it, from a site inside a loop or outside every loop.
type pathEntry struct {
	fn     *ssa.Function
	seen   bool
	looped bool
}

func newPathCounter(counted func(ssa.CallInstruction) bool, inline func(ssa.Instruction) []*ssa.Function) *pathCounter {
	return &pathCounter{
		counted: counted,
		inline:  inline,
		memo:    map[pathEntry]bool{},
		busy:    map[pathEntry]int{},
		looping: map[*ssa.BasicBlock]bool{},
		repeats: map[ssa.CallInstruction]bool{},
	}
}

// unitPaths returns a counter over root's unit, the declared function that holds root with its func literals: follow's functions of the unit run in place, and a call to one outside it is counted when that function reaches a counted call without entering the unit again, so a repeat is a statement of the unit.
func unitPaths(root *ssa.Function, counted func(ssa.CallInstruction) bool, follow func(ssa.Instruction) []*ssa.Function) *pathCounter {
	unit := declaredIn(root)
	pick := func(instr ssa.Instruction, inside bool) []*ssa.Function {
		var out []*ssa.Function
		for _, fn := range follow(instr) {
			if (declaredIn(fn) == unit) == inside {
				out = append(out, fn)
			}
		}
		return out
	}
	reach := newPathCounter(counted, func(instr ssa.Instruction) []*ssa.Function { return pick(instr, false) })
	paths := newPathCounter(func(call ssa.CallInstruction) bool {
		if counted(call) {
			return true
		}
		for _, fn := range pick(call, false) {
			if reach.Reaches(fn) {
				return true
			}
		}
		return false
	}, func(instr ssa.Instruction) []*ssa.Function { return pick(instr, true) })
	return paths
}

// declaredIn returns the declared function whose body holds fn, fn itself when it is no func literal, and the generic function an instance comes from.
func declaredIn(fn *ssa.Function) *ssa.Function {
	for fn.Parent() != nil {
		fn = fn.Parent()
	}
	if fn.Origin() != nil {
		return fn.Origin()
	}
	return fn
}

// Reaches reports whether some path from fn's entry to a return runs a counted call.
func (p *pathCounter) Reaches(fn *ssa.Function) bool {
	p.low = len(p.busy) + 1
	return p.run(fn, false)
}

// Repeats returns the counted calls reached from fn's entry with a counted call already behind them, in source order.
func (p *pathCounter) Repeats(fn *ssa.Function) []ssa.CallInstruction {
	p.low = len(p.busy) + 1
	p.run(fn, false)
	var out []ssa.CallInstruction
	for call := range p.repeats {
		out = append(out, call)
	}
	return sortedByPos(out)
}

// Looped reports whether a repeat runs in a loop, its own or one around a site on its path that calls into its function.
func (p *pathCounter) Looped(call ssa.CallInstruction) bool {
	return p.repeats[call]
}

func (p *pathCounter) run(fn *ssa.Function, seen bool) bool {
	key := pathEntry{fn, seen, p.loops > 0}
	if out, ok := p.memo[key]; ok {
		return out
	}
	if depth, ok := p.busy[key]; ok {
		p.low = min(p.low, depth)
		return seen
	}
	if len(fn.Blocks) == 0 {
		return seen
	}
	depth := len(p.busy) + 1
	p.busy[key] = depth
	defer delete(p.busy, key)
	outer := p.low
	p.low = depth + 1
	out := p.walk(fn, seen)
	if p.low > depth {
		p.memo[key] = out
	}
	p.low = min(outer, p.low)
	return out
}

func (p *pathCounter) walk(fn *ssa.Function, seen bool) bool {
	in := make([]bool, len(fn.Blocks))
	queued := make([]bool, len(fn.Blocks))
	in[0], queued[0] = seen, true
	work := []*ssa.BasicBlock{fn.Blocks[0]}
	out := false
	for len(work) > 0 {
		blk := work[len(work)-1]
		work = work[:len(work)-1]
		cur := p.block(blk, in[blk.Index])
		if _, ret := blk.Instrs[len(blk.Instrs)-1].(*ssa.Return); ret {
			out = out || cur
		}
		for _, succ := range blk.Succs {
			if !queued[succ.Index] || cur && !in[succ.Index] {
				queued[succ.Index] = true
				in[succ.Index] = in[succ.Index] || cur
				work = append(work, succ)
			}
		}
	}
	return out
}

func (p *pathCounter) block(blk *ssa.BasicBlock, seen bool) bool {
	looped := p.inLoop(blk)
	for _, instr := range blk.Instrs {
		if call, ok := instr.(ssa.CallInstruction); ok && p.counted(call) {
			if seen {
				p.repeats[call] = p.repeats[call] || looped || p.loops > 0
			}
			seen = true
			continue
		}
		if fns := p.inline(instr); len(fns) > 0 {
			next := seen
			for _, fn := range fns {
				each := !looped && p.turns != nil && p.turns(instr, fn)
				if looped || each {
					p.loops++
				}
				ran := p.run(fn, seen)
				if each && ran && !seen {
					p.run(fn, true)
				}
				if looped || each {
					p.loops--
				}
				next = next || ran
			}
			seen = next
		}
	}
	return seen
}

func (p *pathCounter) inLoop(blk *ssa.BasicBlock) bool {
	looped, ok := p.looping[blk]
	if !ok {
		looped = inLoop(blk)
		p.looping[blk] = looped
	}
	return looped
}

func inLoop(blk *ssa.BasicBlock) bool {
	return reaches(blk.Succs, blk)
}

func reaches(from []*ssa.BasicBlock, to *ssa.BasicBlock) bool {
	seen := map[*ssa.BasicBlock]bool{}
	queue := append([]*ssa.BasicBlock(nil), from...)
	for len(queue) > 0 {
		blk := queue[0]
		queue = queue[1:]
		if seen[blk] {
			continue
		}
		seen[blk] = true
		if blk == to {
			return true
		}
		queue = append(queue, blk.Succs...)
	}
	return false
}

func sortedByPos(calls []ssa.CallInstruction) []ssa.CallInstruction {
	out := append([]ssa.CallInstruction(nil), calls...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Pos() < out[j-1].Pos(); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
