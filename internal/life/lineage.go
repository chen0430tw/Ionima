package life

// Record 是谱系中的一条：谁生了谁，何时生，何时因何而死。
type Record struct {
	ID         int    `json:"id"`
	Parent     int    `json:"parent"` // 0 表示初始个体
	Generation int    `json:"generation"`
	Born       int    `json:"born"`
	Died       int    `json:"died"` // 0 表示仍存活
	Cause      string `json:"cause,omitempty"`
	Children   []int  `json:"children,omitempty"`
}

// Lineage 持有全部亲子关系与生死记录，只增不删。编号即次序，从 1 开始。
type Lineage struct {
	Records []Record
}

// Get 返回一条记录的副本。
func (l *Lineage) Get(id int) Record { return l.Records[id-1] }

func (l *Lineage) birth(parent, tick int) (id int) {
	id = len(l.Records) + 1
	r := Record{ID: id, Parent: parent, Born: tick}
	if parent != 0 {
		p := &l.Records[parent-1]
		p.Children = append(p.Children, id)
		r.Generation = p.Generation + 1
	}
	l.Records = append(l.Records, r)
	return id
}

func (l *Lineage) death(id, tick int, cause string) {
	r := &l.Records[id-1]
	if r.Died != 0 {
		panic("life: 个体不能死两次")
	}
	r.Died, r.Cause = tick, cause
}

// Founder 追溯到初始祖先。
func (l *Lineage) Founder(id int) int {
	for l.Records[id-1].Parent != 0 {
		id = l.Records[id-1].Parent
	}
	return id
}
