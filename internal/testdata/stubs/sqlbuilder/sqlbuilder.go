package sqlbuilder

type Flavor int

const MySQL Flavor = 1

type JoinOption string

const LeftJoin JoinOption = "LEFT"

func (Flavor) NewSelectBuilder() *SelectBuilder { return &SelectBuilder{} }
func (Flavor) NewInsertBuilder() *InsertBuilder { return &InsertBuilder{} }
func (Flavor) NewUpdateBuilder() *UpdateBuilder { return &UpdateBuilder{} }
func (Flavor) NewDeleteBuilder() *DeleteBuilder { return &DeleteBuilder{} }

type SelectBuilder struct{}

func (sb *SelectBuilder) Select(...string) *SelectBuilder                        { return sb }
func (sb *SelectBuilder) From(...string) *SelectBuilder                          { return sb }
func (sb *SelectBuilder) Join(string, ...string) *SelectBuilder                  { return sb }
func (sb *SelectBuilder) JoinWithOption(JoinOption, string, ...string) *SelectBuilder { return sb }
func (sb *SelectBuilder) Build() (string, []any)                                 { return "", nil }

type InsertBuilder struct{}

func InsertInto(string) *InsertBuilder                       { return &InsertBuilder{} }
func (ib *InsertBuilder) InsertInto(string) *InsertBuilder   { return ib }
func (ib *InsertBuilder) ReplaceInto(string) *InsertBuilder  { return ib }
func (ib *InsertBuilder) Build() (string, []any)             { return "", nil }

type UpdateBuilder struct{}

func Update(...string) *UpdateBuilder                       { return &UpdateBuilder{} }
func (ub *UpdateBuilder) Update(...string) *UpdateBuilder   { return ub }
func (ub *UpdateBuilder) Build() (string, []any)            { return "", nil }

type DeleteBuilder struct{}

func DeleteFrom(...string) *DeleteBuilder                       { return &DeleteBuilder{} }
func (db *DeleteBuilder) DeleteFrom(...string) *DeleteBuilder   { return db }
func (db *DeleteBuilder) Build() (string, []any)                { return "", nil }

type Struct struct{}

func NewStruct(any) *Struct                                    { return &Struct{} }
func (*Struct) SelectFrom(string) *SelectBuilder               { return &SelectBuilder{} }
func (*Struct) Update(string, any) *UpdateBuilder              { return &UpdateBuilder{} }
func (*Struct) InsertInto(string, ...any) *InsertBuilder       { return &InsertBuilder{} }
func (*Struct) DeleteFrom(string) *DeleteBuilder               { return &DeleteBuilder{} }
