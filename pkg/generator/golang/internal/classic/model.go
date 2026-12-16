// TarsGo rendering model, adapted from TarsGo tars2go/ast (see LICENSE).
package classic

import "strings"

type Type byte

const (
	Name Type = iota
	EnumType
	StructType
	TInt
	TBool
	TShort
	TByte
	TLong
	TFloat
	TDouble
	TString
	TVector
	TMap
	TArray
)

// VarType contains variable type(token)
type VarType struct {
	Type     Type     // basic type
	Unsigned bool     // whether unsigned
	TypeSt   string   // custom type name, such as an enumerated struct,at this time Type=Name
	CType    Type     // make sure which type of custom type is,Enum, Struct
	TypeK    *VarType // vector's member variable,the key of map
	TypeV    *VarType // the value of map
	TypeL    int64    // length of array
}

// StructMember member struct.
type StructMember struct {
	Tag       int32
	Require   bool
	Type      *VarType
	Key       string // after the uppercase converted key
	OriginKey string // original key
	Default   string
}

// StructMemberSorter When serializing, make sure the tags are ordered.
type StructMemberSorter []StructMember

func (a StructMemberSorter) Len() int           { return len(a) }
func (a StructMemberSorter) Swap(i, j int)      { a[i], a[j] = a[j], a[i] }
func (a StructMemberSorter) Less(i, j int) bool { return a[i].Tag < a[j].Tag }

// Struct record struct information.
type Struct struct {
	Name                string
	OriginName          string //original name
	Mb                  []StructMember
	DependModule        map[string]bool
	DependModuleWithJce map[string]string
}

// Arg record argument information.
type Arg struct {
	Name       string
	OriginName string //original name
	IsOut      bool
	Type       *VarType
}

// Func record function information.
type Func struct {
	Name       string // after the uppercase converted name
	OriginName string // original name
	HasRet     bool
	RetType    *VarType
	Args       []Arg
}

// Interface record interface information.
type Interface struct {
	Name                string
	OriginName          string // original name
	Funcs               []Func
	DependModule        map[string]bool
	DependModuleWithJce map[string]string
}

// EnumMember record member information.
type EnumMember struct {
	Key   string
	Type  int
	Value int32  //type 0
	Name  string //type 1
}

// Enum record EnumMember information include name.
type Enum struct {
	Module     string
	Name       string
	OriginName string // original name
	Mb         []EnumMember
}

// Const record const information.
type Const struct {
	Type       *VarType
	Name       string
	OriginName string // original name
	Value      string
}

type Module struct {
	Name       string
	OriginName string

	Struct    []Struct
	Enum      []Enum
	Const     []Const
	Interface []Interface
}

// Rename module
func (m *Module) Rename(moduleUpper bool) {
	m.OriginName = m.Name
	if moduleUpper {
		m.Name = UpperFirstLetter(m.Name)
	}
}

// Rename Struct Name { 1 require Mb type}
func (st *Struct) Rename() {
	st.OriginName = st.Name
	st.Name = UpperFirstLetter(st.Name)
	for i := range st.Mb {
		st.Mb[i].OriginKey = st.Mb[i].Key
		st.Mb[i].Key = UpperFirstLetter(st.Mb[i].Key)
	}
}

// Rename Interface Name { Funcs }
func (itf *Interface) Rename() {
	itf.OriginName = itf.Name
	itf.Name = UpperFirstLetter(itf.Name)
	for i := range itf.Funcs {
		itf.Funcs[i].Rename()
	}
}

// Rename Enum Name { Mb }
func (en *Enum) Rename() {
	en.OriginName = en.Name
	en.Name = UpperFirstLetter(en.Name)
	for i := range en.Mb {
		en.Mb[i].Key = UpperFirstLetter(en.Mb[i].Key)
	}
}

// Rename Const Name
func (cst *Const) Rename() {
	cst.OriginName = cst.Name
	cst.Name = UpperFirstLetter(cst.Name)
}

// Rename Func Name { Args }
// type Funcs (arg ArgType), in case keyword and name conflicts, arg name need to capitalize.
// Funcs (type int32)
func (fun *Func) Rename() {
	fun.OriginName = fun.Name
	fun.Name = UpperFirstLetter(fun.Name)
	for i := range fun.Args {
		fun.Args[i].OriginName = fun.Args[i].Name
		// func args do not upper firs
		// fun.Args[i].Name = UpperFirstLetter(fun.Args[i].Name)
	}
}

// UpperFirstLetter Initial capitalization
func UpperFirstLetter(s string) string {
	if len(s) == 0 {
		return ""
	}
	if len(s) == 1 {
		return strings.ToUpper(string(s[0]))
	}
	return strings.ToUpper(string(s[0])) + s[1:]
}
