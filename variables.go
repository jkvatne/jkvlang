package main

import (
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"github.com/jkvatne/jkv/code"
)

type VarDef struct {
	Typ         *TypeDef
	Name        string
	MangledName string
	IsInputType bool // The variable is a formal parameter with the "in" specifier, meaning the function takes ownership.
	BlockLevel  int
	IsGlobal    bool
	IsOnce      bool
	Offset      int
	IsIndirect  bool
	Destroyed   bool
	constValue  string
	IsReturned  bool
	IsArg       bool
	IsNew       bool
}

var VarDefs map[string]*VarDef
var LastGlobalConstValue string
var LastGlobalConstType *TypeDef

func InitVarDefs() {
	VarDefs = make(map[string]*VarDef)
	VarDefs["err"] = &VarDef{Name: "err", Typ: &StringType, IsGlobal: true}
	VarDefs["argc"] = &VarDef{Name: "argc", Typ: &I64Type, IsGlobal: true}
	VarDefs["argv"] = &VarDef{Name: "argv", Typ: &I64Type, IsGlobal: true}
	VarDefs["env"] = &VarDef{Name: "env", Typ: &I64Type, IsGlobal: true}
	VarDefs["args"] = &VarDef{Name: "args", Typ: &SliceType, IsGlobal: true}
	VarDefs["envs"] = &VarDef{Name: "envs", Typ: &SliceType, IsGlobal: true}
	VarDefs["envc"] = &VarDef{Name: "envc", Typ: &I64Type, IsGlobal: true}
	VarDefs["start_ticks"] = &VarDef{Name: "start_ticks", Typ: &I64Type, IsGlobal: true}
	VarDefs["tick_count"] = &VarDef{Name: "tick_count", Typ: &I64Type, IsGlobal: true}
	VarDefs["tick_frequency"] = &VarDef{Name: "tick_frequency", Typ: &I64Type, IsGlobal: true}
}

func init() {
	InitVarDefs()
}

func VarReset() {
	for _, v := range VarDefs {
		if v.Typ.Pt != code.TYP_ERROR && !v.IsGlobal {
			delete(VarDefs, v.Name)
		}
	}
}

func (v *VarDef) Size() int {
	return code.PrimaryTypeSizes[v.Typ.Pt]
}

// AddLocalPar is called from ParseFormalArgList
// The name "par" should be used only for formal parameters
func AddLocalPar(s *State, name string, typ *TypeDef) (*VarDef, error) {
	_, ok := VarDefs[name]
	if ok {
		return nil, fmt.Errorf("parameter  '%s' re-uses global variable name", name)
	}
	v := &VarDef{Name: name, Typ: typ, IsArg: true}
	s.ParCount++
	v.Offset = 8 + s.ParCount*8
	VarDefs[name] = v
	return v, nil
}

func AddGlobalOnce(s *State, id string, typ *TypeDef) (*VarDef, error) {
	v := VarDefs[id]
	if v != nil {
		return nil, fmt.Errorf("constant '%s' is re-declared", id)
	}
	v = &VarDef{Name: id, Typ: typ, IsGlobal: true, IsOnce: true}
	VarDefs[id] = v
	return v, nil
}

func AddGlobalConst(s *State, id string, typ *TypeDef) (*VarDef, error) {
	v := VarDefs[id]
	if v != nil {
		return nil, fmt.Errorf("constant '%s' is re-declared", id)
	}
	v = &VarDef{Name: id, Typ: typ, IsGlobal: true}
	v.MangledName = s.Mangle(id)
	VarDefs[id] = v
	return v, nil
}

func AddLocalVar(s *State, id string, typ *TypeDef) *VarDef {
	v := VarDefs[id]
	if v == nil {
		slog.Debug("AddLocalVar", "id", id)
		v = &VarDef{Name: id, Typ: typ, BlockLevel: s.BlockLevel}
		VarDefs[id] = v
		v.Offset = -code.LocalSp*8 - 8
	}
	return v
}

func FreeLocalVar(id string, comment string) (err error) {
	v, ok := VarDefs[id]
	if !ok {
		return fmt.Errorf("local variable '%s' is not defined", id)
	}
	if v != nil && v.Typ.Pt >= code.TYP_STRING && !v.Destroyed {
		// Free variable
		EmitComment("Free variable " + id + " (" + comment + ")")
		if v.Typ.Pt == code.TYP_STRING {
			slog.Debug("Free string", "id", v.Name)
			EmitLoad(8, v.Offset, "DeleteLocalVar string '"+v.Name+"'")
			EmitFreeString("")
		} else if v.Typ.Pt == code.TYP_STRUCT {
			// Load local var pointer into rax
			slog.Debug("Free struct", "id", v.Name)
			EmitLoad(8, v.Offset, "DeleteLocalVar struct "+v.Name)
			err = FreeStruct(v.Typ)
		} else if v.Typ.Pt == code.TYP_SLICE && !v.IsGlobal {
			// Load local var pointer into rax
			slog.Debug("Free slice", "id", v.Name)
			EmitLoad(8, v.Offset, "DeleteLocalVar slice "+v.Name)
			EmitFreeSlice(v.Typ)
		}
	}
	return nil
}

func DeleteLocalVar(id string, comment string) (err error) {
	err = FreeLocalVar(id, comment)
	if err != nil {
		return err
	}
	slog.Debug("DeleteLocalVar", "id", id)
	delete(VarDefs, id)
	return nil
}

// FreeBlockVarsNoDelete frees all local variables with level higher or equal to the given level
func FreeBlockVarsNoDelete(s *State, level int, comment string) (err error) {
	n := 0
	for _, v := range VarDefs {
		if v.BlockLevel >= level {
			n++
			code.SetUndef()
			err = FreeLocalVar(v.Name, comment+" level="+strconv.Itoa(level)+" blocklevel="+strconv.Itoa(v.BlockLevel))
			if err != nil {
				return err
			}
		}
	}
	if n > 0 {
		slog.Debug("FreeBlockVarsNoDelete:", "Func", s.currentFuncDef.name, "Line", code.LineNum, "Level", level, "Count", n)
		EmitAddToSp(-n, "Free block vars no delete for level "+strconv.Itoa(level)+". "+comment)
		code.LocalSp += n
	}
	return err
}

// FreeBlockVars frees all local variables with level higher or equal to the given level
func FreeBlockVars(s *State, level int, comment string) (err error) {
	n := 0
	EmitComment("FreeBlockVars: " + comment)
	for _, v := range VarDefs {
		if v.BlockLevel >= level && !v.IsGlobal {
			code.SetUndef()
			err = DeleteLocalVar(v.Name, "DeleteLocalVar name="+v.Name+" level="+strconv.Itoa(level)+" blocklevel="+strconv.Itoa(v.BlockLevel))
			n++
			if err != nil {
				return err
			}
		}
	}
	if n > 0 {
		slog.Debug("FreeBlockVars:", "Func", s.currentFuncDef.name, "Line", code.LineNum, "Level", level, "Count", n)
		EmitAddToSp(-n, "FreeBlockVars: level="+strconv.Itoa(level))
	}
	return nil
}

func ParseStructType(s *State) (*TypeDef, error) {
	packed := false
	if s.found(TOK_PACKED) {
		packed = true
	}
	if !s.found(TOK_LBRACE) {
		return nil, fmt.Errorf("expected {, found " + s.tokenString)
	}
	t := &TypeDef{Pt: code.TYP_STRUCT}
	t.Fields = make(map[string]*TypeDef)
	t.Offsets = make(map[string]int)
	keys := make([]string, 0, len(t.Fields))
	count := 0
	for {
		fieldName := s.tokenString
		_, ok := t.Fields[fieldName]
		keys = append(keys, fieldName)
		if ok {
			t.Fields = nil
			return nil, fmt.Errorf("field \"%s\" already defined", fieldName)
		}
		s.next()
		fieldTypeName := s.tokenString
		ft, ok := TypeDefs[fieldTypeName]
		if !ok {
			return nil, fmt.Errorf("unknown type \"%s\"", fieldTypeName)
		}
		count++
		t.Fields[fieldName] = ft
		s.next()
		if s.token == TOK_RBRACE {
			break
		}
	}
	// Sort fields with largest fields first, to avoid mis-alignment when fields are small.
	// First extract the keys into a slice
	ofs := 0
	if packed {
		// Use given sequence
		for _, k := range keys {
			f := t.Fields[k]
			n := f.Pt.Size()
			n = min(n, 4) // Limit the offset to multiple of 4 bytes
			// The offset must be a multiple of the field size
			if n > 0 && ofs%n != 0 {
				ofs += n - (ofs % n)
				fmt.Printf("!!!!! Warning - had to pad the fields for field %s in %s\n", k, t.Name())
			}
			t.Offsets[k] = ofs
			// fmt.Printf("Field %15s length %d offset %d\n", k, n, ofs)
			ofs += f.Pt.Size()
		}
	} else {
		// Sort the keys alphabetic.
		sort.Strings(keys)
		for _, k := range keys {
			f := t.Fields[k]
			if f.Pt.Size() == 8 {
				t.Offsets[k] = ofs
				ofs += 8
			}
		}
		for _, k := range keys {
			f := t.Fields[k]
			if f.Pt.Size() == 4 {
				t.Offsets[k] = ofs
				ofs += 4
			}
		}
		for _, k := range keys {
			f := t.Fields[k]
			if f.Pt.Size() == 2 {
				t.Offsets[k] = ofs
				ofs += 2
			}
		}
		for _, k := range keys {
			f := t.Fields[k]
			if f.Pt.Size() == 1 {
				t.Offsets[k] = ofs
				ofs += 1
			}
		}
	}
	t.StructSize = (ofs + 7) & 0xFFFFFFF8
	s.next()
	return t, nil
}

func ParseSlice(s *State) (*TypeDef, error) {
	if !s.found(TOK_RBRACK) {
		return nil, fmt.Errorf("fixed size arrays not implemented yet")
	}
	t := &TypeDef{Pt: code.TYP_SLICE}
	var ok bool
	t.Element, ok = TypeDefs[s.tokenString]
	if !ok {
		return nil, fmt.Errorf("unknown type \"%s\"", s.tokenString)
	}
	s.next()
	return t, nil
}

// ParseType expects that the current token is an id for a new or existing type
func ParseType(s *State) (*TypeDef, error) {
	var err error
	if s.found(TOK_STRUCT) {
		return ParseStructType(s)
	}
	if s.found(TOK_LBRACK) {
		return ParseSlice(s)
	}
	id := s.tokenString
	s.next()
	if s.token == TOK_DOT {
		s.next()
		n := s.tokenString
		if n[0] > 'Z' {
			return nil, fmt.Errorf("imported types must start with a capital letter: '%s'", id)
		}
		id = id + SepChar + n
		s.next()
	} else if id[0] > 'Z' && !strings.Contains(id, SepChar) {
		return nil, fmt.Errorf("types must start with a capital letter A..Z: '%s'", id)
	}
	typ, ok := TypeDefs[id]
	if !ok {
		return nil, fmt.Errorf("unknown type: \"%s\"", id)
	}
	return typ, err
}
