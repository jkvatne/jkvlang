package main

import (
	"github.com/jkvatne/jkv/code"
)

type TypeDef struct {
	Pt       code.PrimaryType
	TypeName string
	Builtin  bool
	// StructSize is the total size of a struct
	StructSize int
	// Data offset is the offset from the start of a string/slice/buffer to the actual data contents (i.e. first element)
	DataOffset int
	// Element
	Element *TypeDef
	Fields  map[string]*TypeDef
	Offsets map[string]int
	Extern  bool
}

var TypeDefs map[string]*TypeDef

var BoolType = TypeDef{Pt: code.TYP_BOOL, TypeName: "Bool", Builtin: true}
var NoneType = TypeDef{Pt: code.TYP_NONE, TypeName: "None", Builtin: true}
var PtrType = TypeDef{Pt: code.TYP_PTR, TypeName: "Ptr", Builtin: true}
var I32Type = TypeDef{Pt: code.TYP_I32, TypeName: "I32", Builtin: true}
var U32Type = TypeDef{Pt: code.TYP_U32, TypeName: "U32", Builtin: true}
var I16Type = TypeDef{Pt: code.TYP_I16, TypeName: "I16", Builtin: true}
var U16Type = TypeDef{Pt: code.TYP_U16, TypeName: "U16", Builtin: true}
var U8Type = TypeDef{Pt: code.TYP_U8, TypeName: "U8", Builtin: true}
var I64Type = TypeDef{Pt: code.TYP_I64, TypeName: "I64", Builtin: true}
var U64Type = TypeDef{Pt: code.TYP_U64, TypeName: "U64", Builtin: true}
var F64Type = TypeDef{Pt: code.TYP_F64, TypeName: "F64", Builtin: true}
var F32Type = TypeDef{Pt: code.TYP_F32, TypeName: "F32", Builtin: true}
var AnyType = TypeDef{Pt: code.TYP_NONE, TypeName: "Any", Builtin: true}
var StringType = TypeDef{Pt: code.TYP_STRING, TypeName: "String", Builtin: true, DataOffset: 8, Element: &U8Type}
var SliceType = TypeDef{Pt: code.TYP_SLICE, TypeName: "Slice", Builtin: true, DataOffset: 8, Element: &StringType}
var StructType = TypeDef{Pt: code.TYP_STRUCT, TypeName: "Struct", Builtin: true, DataOffset: 0, Element: &AnyType}

func InitTypes() {
	TypeDefs = make(map[string]*TypeDef)
	for t := code.TYP_NONE; t < code.TYP_COUNT; t++ {
		TypeDefs[code.PrimaryTypeNames[t]] = &TypeDef{Pt: t, TypeName: code.PrimaryTypeNames[t], Builtin: true}
	}
	TypeDefs["String"].DataOffset = 8
	TypeDefs["U64arr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "U64arr", Element: &U64Type, DataOffset: 8, Builtin: true}
	TypeDefs["I64arr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "I64arr", Element: &I64Type, DataOffset: 8, Builtin: true}
	TypeDefs["I32arr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "I32arr", Element: &I32Type, DataOffset: 8, Builtin: true}
	TypeDefs["U32arr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "U32arr", Element: &U32Type, DataOffset: 8, Builtin: true}
	TypeDefs["U8arr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "U8arr", Element: &U8Type, DataOffset: 8, Builtin: true}
	TypeDefs["F64arr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "F64arr", Element: &F64Type, DataOffset: 8, Builtin: true}
	TypeDefs["F32arr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "F32arr", Element: &F32Type, DataOffset: 8, Builtin: true}
	TypeDefs["StringArr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "StringArr", Element: &StringType, DataOffset: 8, Builtin: true}
	TypeDefs["PtrArr"] = &TypeDef{Pt: code.TYP_SLICE, TypeName: "PtrArr", Element: &PtrType, DataOffset: 8, Builtin: true}
}

func (t *TypeDef) Size() int {
	if t == nil {
		panic("Internal error")
	}
	if t.Pt == code.TYP_STRUCT {
		return t.StructSize
	}
	return t.Pt.Size()
}

func (t *TypeDef) Name() string {
	return t.TypeName
}

func AddType(name string, typ *TypeDef) {
	TypeDefs[name] = typ
}

// CanAssign : Given a constant value, can we assign it to the dst variable?
func CanAssign(dst code.PrimaryType, value *ValueDef) bool {
	src := value.Typ.Pt
	if src == dst {
		return true
	}
	if value.IsConst {
		f, err := StrToConst(value.StringValue)
		if err != nil {
			return false
		}
		return dst == code.TYP_U8 && f >= 0 && f <= 255 ||
			dst == code.TYP_F32 && value.Typ.Pt == code.TYP_F64 ||
			dst == code.TYP_I16 && f >= -32768 && f <= 32767 ||
			dst == code.TYP_U16 && f >= -65535 && f <= 65535 ||
			dst == code.TYP_I32 && f >= -2147483648 && f <= 2147483647 ||
			dst == code.TYP_U32 && f >= 0 && f <= 4294967296 ||
			dst == code.TYP_I64 && f >= -9223372036854775808 && f <= 9223372036854775807 ||
			dst == code.TYP_U64 && f >= 0 && f <= 18446744073709551615 ||
			dst == code.TYP_STRING && f >= 0 && f <= 255
	}

	if value.Typ.Pt.IsInteger() && dst == code.TYP_STRING {
		return true
	}
	if value.Typ.Pt == code.TYP_U64 && dst == code.TYP_PTR {
		return true
	}
	if value.Typ.Pt == code.TYP_PTR && (dst == code.TYP_I64 || dst == code.TYP_U64) {
		return true
	}
	if dst == code.TYP_I16 && (src == code.TYP_I16 || src == code.TYP_U8) {
		return true
	}
	if dst == code.TYP_I32 && (src == code.TYP_I16 || src == code.TYP_U8 || src == code.TYP_U16) {
		return true
	}
	if dst == code.TYP_I64 && (src == code.TYP_I32 || src == code.TYP_U32 || src == code.TYP_U16 || src == code.TYP_I16 || src == code.TYP_U8) {
		return true
	}
	if dst == code.TYP_U16 && src == code.TYP_U8 {
		return true
	}
	if dst == code.TYP_U32 && (src == code.TYP_U16 || src == code.TYP_U8) {
		return true
	}
	if dst == code.TYP_U64 && (src == code.TYP_U32 || src == code.TYP_U16 || src == code.TYP_U8) {
		return true
	}
	if dst == code.TYP_F64 && src == code.TYP_F32 {
		return true
	}

	f, _ := StrToConst(value.StringValue)
	if value.Typ.Pt == code.TYP_U8 && dst == code.TYP_STRING {
		return true
	}
	if dst == value.Typ.Pt {
		return true
	}
	if dst == code.TYP_F64 {
		return true
	}
	// TODO Check range if F64
	if dst == code.TYP_F32 {
		return true
	}
	if dst < code.TYP_U8 || dst > code.TYP_F64 {
		return false
	}
	if src == code.TYP_BOOL {
		return true
	}
	return dst == code.TYP_I64 ||
		dst == code.TYP_U8 && f >= 0 && f <= 255 ||
		dst == code.TYP_I16 && f >= -32768 && f <= 32767 ||
		dst == code.TYP_U16 && f >= -65535 && f <= 65535 ||
		dst == code.TYP_I32 && f >= -2147483648 && f <= 2147483647 ||
		dst == code.TYP_U32 && f >= 0 && f <= 4294967296
}
