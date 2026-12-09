package rules

import "golang.org/x/tools/go/ssa"

// pathCounter finds the counted calls that run after another counted call on one execution path, a call in a loop following itself.
//
// counted selects the calls being counted. inline returns the function an
// instruction runs in place, such as a same-package helper or a transaction
// callback, whose paths join the caller's at that instruction.
type pathCounter struct {
	counted func(ssa.CallInstruction) bool
	inline  func(ssa.Instruction) *ssa.Function
	memo    map[pathEntry]bool
	busy    map[pathEntry]bool
	repeats map[ssa.CallInstruction]bool
}

// pathEntry is a function entered with or without a counted call behind it.
type pathEntry struct {
	fn   *ssa.Function
	seen bool
}

func newPathCounter(counted func(ssa.CallInstruction) bool, inline func(ssa.Instruction) *ssa.Function) *pathCounter {
	return &pathCounter{
		counted: counted,
		inline:  inline,
		memo:    map[pathEntry]bool{},
		busy:    map[pathEntry]bool{},
		repeats: map[ssa.CallInstruction]bool{},
	}
}

// Repeats returns the counted calls reached from fn's entry with a counted call already behind them, in source order.
func (p *pathCounter) Repeats(fn *ssa.Function) []ssa.CallInstruction {
	p.run(fn, false)
	var out []ssa.CallInstruction
	for call := range p.repeats {
		out = append(out, call)
	}
	return sortedByPos(out)
}

func (p *pathCounter) run(fn *ssa.Function, seen bool) bool {
	key := pathEntry{fn, seen}
	if out, ok := p.memo[key]; ok {
		return out
	}
	if p.busy[key] || len(fn.Blocks) == 0 {
		return seen
	}
	p.busy[key] = true
	defer delete(p.busy, key)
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
	p.memo[key] = out
	return out
}

func (p *pathCounter) block(blk *ssa.BasicBlock, seen bool) bool {
	for _, instr := range blk.Instrs {
		if call, ok := instr.(ssa.CallInstruction); ok && p.counted(call) {
			if seen {
				p.repeats[call] = true
			}
			seen = true
			continue
		}
		if fn := p.inline(instr); fn != nil {
			seen = p.run(fn, seen)
		}
	}
	return seen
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
