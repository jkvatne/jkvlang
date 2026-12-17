package main

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/jkvatne/jkv/code"
)

// TypeFromConstValue generates a type from a constant value.
// If the value is an integer constant and value is a new variable, we default
// to I32 instead of U8 for small constants.
func TypeFromConstValue(value *ValueDef) (*TypeDef, error) {
	s := value.StringValue
	if s != "" {
		if strings.Contains(s, ".") || strings.Contains(s, "e") && !strings.Contains(strings.ToLower(s), "x") {
			return &F64Type, nil
		}
		if s[0] == '-' {
			s = s[1:]
		}
		if s[0] >= '0' && s[0] <= '9' {
			x, err := strconv.ParseUint(s, 0, 64)
			if err != nil {
				return nil, err
			}
			if x > 0x7FFFFFFFFFFFFFFF {
				return &U64Type, nil
			} else if x > 0x7FFFFFFF {
				return &I64Type, nil
			}
			return &I32Type, nil
		}
		return &StringType, nil
	} else if value.Typ.Pt == code.TYP_BOOL {
		return &BoolType, nil
	}
	return nil, fmt.Errorf("no type for variable")
}

// UpdateType updates the type of value if it is not already set.
func UpdateType(value *ValueDef) error {
	if value.Typ == nil {
		var err error
		if !value.IsConst {
			return fmt.Errorf("not a constant")
		}
		value.Typ, err = TypeFromConstValue(value)
		if err != nil {
			return fmt.Errorf("type conversion with unknown type")
		}
	}
	return nil
}

// GenerateAssignment generates code for generic assignments, including +=, -= etc.
// lvalue is the left side, and value the right side of the equal sign.
// The op is already verified to be one of the assignment operators.
func GenerateAssignment(op Token, lvalue *ValueDef, value *ValueDef) (err error) {
	isNew := lvalue.Typ == nil
	// Set lvalue type if not already set. Needed for new variables.
	if lvalue.Typ == nil && value.Typ == nil && op == TOK_ASSIGN {
		value.Typ, err = TypeFromConstValue(value)
	}
	if lvalue.Typ == nil {
		lvalue.Typ = value.Typ
		if lvalue.localVar != nil {
			if lvalue.localVar.Typ != nil {
				panic("Can not change existing localVar type")
			}
			lvalue.localVar.Typ = value.Typ
		}
	}
	if lvalue.localVar != nil {
		lvalue.localVar.IsNew = isNew
	}
	// Check types to see if the value can be assigned to the lvalue
	if !CanAssign(lvalue.Typ.Pt, value) {
		return fmt.Errorf(" could not assign type %s to type %s", value.Typ.Pt.Name(), lvalue.Typ.Pt.Name())
	}

	// Check type of left and right side and handle indirect, local, const, var
	if lvalue.IsIndirect && value.HasValue() {
		// Assign constant to indirect variable
		return AssignIndirectConst(op, lvalue, value)
	} else if lvalue.IsIndirect && !value.HasValue() {
		// Assign evaluated value to indirect variable
		return AssignIndirectExpression(op, lvalue, value)
	} else if value.HasValue() {
		// Assign constant to local variable
		return AssignVariableConst(op, lvalue, value)
	}
	// Assign evaluated value to local variable
	err = AssignVariableExpression(op, lvalue, value, isNew)
	code.SetSp()
	return err
}

func StrToConst(s string) (float64, error) {
	if strings.Contains(s, "0x") {
		v, err := strconv.ParseUint(s, 0, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid integer value: %s", s)
		}
		return float64(v), nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid integer value: %s", s)
	}
	// TODO: Check range
	return f, nil
}

func AssignVariableConst(op Token, lvalue *ValueDef, value *ValueDef) error {
	if lvalue.localVar != nil && lvalue.localVar.Name == "err" {
		if value.IsConst {
			EmitStoreErr(value.StringValue)
		} else {
			EmitAssertTosInRax("")
			EmitStoreErr("rax")
		}
		return nil
	}
	if lvalue.Offset == 0 {
		return fmt.Errorf("local variable adr is zero")
	}
	if lvalue.Typ.Pt == code.TYP_STRING && value.Typ.Pt == code.TYP_STRING {
		if op == TOK_ASSIGN {
			// Handle assigning a const string to a string variable
			return EmitAssignVariableConstStrStr(lvalue.Offset, value.StringLitNo, lvalue.localVar.IsNew)
		} else if op == TOK_PLUS_ASSIGN {
			// Handle appending a const string to a string variable
			return EmitAppendVariableConstStrStr(lvalue.Offset, value.StringLitNo)
		}
	} else if lvalue.Typ.Pt == code.TYP_U64 {
		val, err := strconv.ParseUint(value.StringValue, 0, 64)
		if err != nil {
			return fmt.Errorf("invalid integer: %s", value.StringValue)
		}
		return EmitAssignVariableConstInt(op, lvalue.Offset, lvalue.Typ.Pt.Size(), val, "")
	} else if lvalue.Typ.Pt == code.TYP_STRING && value.Typ.Pt.IsInteger() && op == TOK_PLUS_ASSIGN {
		// Handle appending a single character to a string
		val, err := strconv.ParseInt(value.StringValue, 0, 64)
		if err != nil {
			return fmt.Errorf("invalid integer: %s", value.StringValue)
		}
		return EmitAssignVariableConstStrChar(op, lvalue.Offset, int(val))
	} else if lvalue.Typ.Pt.IsInteger() && value.Typ.Pt.IsInteger() {
		val, err := strconv.ParseInt(value.StringValue, 0, 64)
		if err != nil {
			return fmt.Errorf("invalid integer: %s", value.StringValue)
		}
		return EmitAssignVariableConstInt(op, lvalue.Offset, lvalue.Typ.Pt.Size(), uint64(val), "")
	} else if lvalue.Typ.Pt == code.TYP_F64 {
		f, err := strconv.ParseFloat(value.StringValue, 64)
		if err != nil {
			return fmt.Errorf("invalid float: %s", value.StringValue)
		}
		return EmitAssignVariableConstF64(op, lvalue.Offset, f, "")
	} else if lvalue.Typ.Pt == code.TYP_F32 {
		f, err := strconv.ParseFloat(value.StringValue, 64)
		if err != nil {
			return fmt.Errorf("invalid float: %s", value.StringValue)
		}
		return EmitAssignVariableConstF32(op, lvalue.Offset, float32(f), "")
	} else if lvalue.Typ.Pt == code.TYP_BOOL {
		if value.StringValue == "false" || value.StringValue == "0" || value.StringValue == "nil" {
			return EmitAssignVariableConstInt(op, lvalue.Offset, lvalue.Typ.Pt.Size(), 0, "")
		}
		return EmitAssignVariableConstInt(op, lvalue.Offset, lvalue.Typ.Pt.Size(), 1, "")
	}
	return fmt.Errorf("Can not assign %s to %s", value.Typ.Name(), lvalue.Typ.Name())
}

func AssignStruct(lvalue *ValueDef, isNew bool) (err error) {
	if !isNew {
		lbl := EmitCheckForOldStruct(lvalue.Offset)
		err = FreeStruct(lvalue.Typ)
		if err != nil {
			return err
		}
		EmitLabel(lbl, "")
		code.SetSp()
	}
	return EmitAssignVariableExpressionStruct(lvalue.Offset, "Assign struct to "+lvalue.localVar.Name)
}

func AssignVariableExpression(op Token, lvalue *ValueDef, value *ValueDef, isNew bool) error {
	if lvalue.Typ.Pt == code.TYP_PTR && lvalue.localVar != nil && lvalue.localVar.IsGlobal && lvalue.localVar.constValue == "" {
		EmitAssertTosInRax("")
		emit("mov", "["+lvalue.localVar.Name+"]", "rax", "")
		code.SetUndef()
		return nil
	}
	if lvalue.Offset == 0 {
		return fmt.Errorf("Can not assign to %s", lvalue.localVar.Name)
	}
	if lvalue.Typ.Pt == code.TYP_STRING && value.Typ.Pt == code.TYP_STRING {
		if op == TOK_ASSIGN {
			// Handle assigning a string expression to a string variable
			return EmitAssignVariableExpressionStrStr(lvalue.Offset, lvalue.localVar.IsNew)
		} else if op == TOK_PLUS_ASSIGN {
			// Handle appending a string expression to a string variable
			return EmitAppendVariableExpressionStrStr(lvalue.Offset)
		}
	} else if lvalue.Typ.Pt == code.TYP_STRING && value.Typ.Pt.IsInteger() && op == TOK_PLUS_ASSIGN {
		return EmitAppendVariableExpressionStrChar(lvalue.Offset)
	} else if lvalue.Typ.Pt.IsInteger() {
		return EmitAssignVariableExpressionInt(op, lvalue.Typ.Pt.Size(), lvalue.Offset, "Assign int to "+lvalue.localVar.Name)
	} else if lvalue.Typ.Pt == code.TYP_F64 {
		if lvalue.Offset < 16 && lvalue.Offset >= 0 {
			EmitFlushRax("")
		}
		return EmitAssignVariableExpressionF64(op, lvalue.Offset, "Assign F64 to "+lvalue.localVar.Name)
	} else if lvalue.Typ.Pt == code.TYP_F32 {
		return EmitAssignVariableExpressionF32(op, lvalue.Offset, "Assign F32 to "+lvalue.localVar.Name)
	} else if lvalue.Typ.Pt == code.TYP_STRUCT && value.Typ.Pt == code.TYP_STRUCT && op == TOK_ASSIGN {
		return AssignStruct(lvalue, isNew)
	} else if lvalue.Typ.Pt == code.TYP_SLICE && value.Typ.Pt == code.TYP_SLICE && op == TOK_ASSIGN {
		return EmitAssignVariableExpressionSlice(lvalue.Offset, "Assign struct to "+lvalue.localVar.Name)
	} else if lvalue.Typ.Pt == code.TYP_BOOL {
		return EmitAssignVariableExpressionInt(op, lvalue.Typ.Pt.Size(), lvalue.Offset, "Assign int to "+lvalue.localVar.Name)
	} else if lvalue.Typ.Pt == code.TYP_PTR && value.Typ.Pt == code.TYP_PTR && op == TOK_ASSIGN {
		return EmitAssignVariableExpressionInt(op, lvalue.Typ.Pt.Size(), lvalue.Offset, "Assign pointer to "+lvalue.localVar.Name)
	} else {
		return fmt.Errorf("Can not assign %s to %s", value.Typ.Name(), lvalue.Typ.Name())
	}
	return nil
}

func AssignIndirectConst(op Token, lvalue *ValueDef, value *ValueDef) error {
	if lvalue.Typ.Pt == code.TYP_STRING && value.Typ.Pt == code.TYP_STRING {
		if op == TOK_ASSIGN {
			return EmitAssignIndirectConstStrStr(value.StringLitNo)
		} else if op == TOK_PLUS_ASSIGN {
			return EmitAppendIndirectConstStrStr(value.StringLitNo)
		}
	} else {
		f, err := StrToConst(value.StringValue)
		if err != nil {
			return fmt.Errorf("AssignIndirectConst: invalid constant %s", value.StringValue)
		}
		if lvalue.Typ.Pt == code.TYP_STRING && value.Typ.Pt.IsInteger() && op == TOK_PLUS_ASSIGN {
			return EmitAppendIndirectConstStrChar(int(f))
		} else if lvalue.Typ.Pt.IsInteger() {
			return EmitAssignIndirectConstInt(op, lvalue.Typ.Pt.Size(), int64(f), "")
		} else if lvalue.Typ.Pt == code.TYP_F64 {
			return EmitOpAssignIndirectConstF64(op, f)
		} else if lvalue.Typ.Pt == code.TYP_F32 {
			return EmitOpAssignIndirectConstF32(op, float32(f))
		} else if lvalue.Typ.Pt == code.TYP_BOOL && value.Typ.Pt == code.TYP_BOOL {
			return EmitAssignIndirectConstInt(op, 1, int64(f), "")
		}
	}
	return fmt.Errorf("2 %s not implemented for %s", op.Name(), value.Typ.Name())
}

func AssignIndirectExpression(op Token, lvalue *ValueDef, value *ValueDef) (err error) {
	EmitAssertTosInRax("")
	emit("pop", "rdi", "", "rdi is now indirect pointer, rax=result of expression")
	if value.Typ.Pt == code.TYP_STRING && op == TOK_ASSIGN {
		return EmitAssignIndirectExpressionStrStr()
	} else if lvalue.Typ.Pt == code.TYP_STRING && value.Typ.Pt == code.TYP_STRING && op == TOK_PLUS_ASSIGN {
		return EmitAppendIndirectExpressionStrStr()
	} else if lvalue.Typ.Pt == code.TYP_STRING && value.Typ.Pt.IsInteger() && op == TOK_PLUS_ASSIGN {
		return EmitAppendIndirectExpressionStrChar()
	} else if lvalue.Typ.Pt.IsInteger() && value.Typ.Pt.IsInteger() {
		return EmitAssignIndirectExpressionInt(op, lvalue.Typ.Pt.Size())
	} else if value.Typ.Pt == code.TYP_F64 {
		return EmitAssignIndirectExpressionF64(op)
	} else if value.Typ.Pt == code.TYP_F32 {
		return EmitAssignIndirectExpressionF32(op)
	} else if op == TOK_ASSIGN && lvalue.Typ.Pt == code.TYP_SLICE && value.Typ.Pt == code.TYP_SLICE {
		return EmitAssignIndirectExpressionSlice()
	} else if op == TOK_ASSIGN && lvalue.Typ.Pt == code.TYP_STRUCT && value.Typ.Pt == code.TYP_STRUCT {
		return EmitAssignIndirectExpressionStruct()
	} else if op == TOK_ASSIGN && lvalue.Typ.Pt == code.TYP_PTR && value.Typ.Pt == code.TYP_PTR {
		return EmitAssignIndirectExpressionInt(op, 8)
	}
	return fmt.Errorf("AssignIndirectExpression: %s not implemented for %s", op.Name(), value.Typ.Name())
}

// ParseFormalArgList parses the function definition and returns a list of formal arguments
func ParseFormalArgList(s *State) ([]*VarDef, error) {
	var parList []*VarDef
	s.ParCount = 0
	for {
		if s.token == TOK_RPAR {
			break
		}
		if s.token != TOK_ID {
			return parList, fmt.Errorf("expected argument name but got %s", s.tokenString)
		}
		id := s.tokenString
		s.next()
		typ, err := ParseType(s)
		if err != nil {
			return parList, err
		}
		// Add argument with its implied type, storing it as a local variable
		v, err := AddLocalPar(s, id, typ)
		if err != nil {
			return nil, err
		}
		parList = append(parList, v)
		if s.token == TOK_RPAR {
			break
		}
		if s.token != TOK_COMMA {
			return parList, fmt.Errorf("expected comma or right parenthesis but got %s", s.tokenString)
		}
		s.next()
	}
	if s.token != TOK_RPAR {
		return parList, fmt.Errorf("expected ')' but got %s", s.tokenString)
	}
	s.next()
	return parList, nil
}

// ParseLvalueList parses a list of lvalues to the left of = , += etc.
// The first identifier is given in parameter id.
func ParseLvalueList(s *State, id string) (lvalues []*ValueDef, err error) {
	// For each lvalue, separated by comma. The identifier is already in the id variable
	for {
		lvalue, err2 := ParseLvalue(s, id)
		EmitFlushRax("")
		if err2 != nil {
			return nil, err2
		}
		if lvalue == nil {
			return nil, nil
		}
		EmitFlushRax("Assure pointer is on stack")
		lvalues = append(lvalues, lvalue)
		if !s.found(TOK_COMMA) {
			break
		}
		// ALl lvalues must start with an identifier
		if s.token != TOK_ID {
			return nil, fmt.Errorf("expected variable name after comma, but but got %s", s.tokenString)
		}
		id = s.tokenString
		s.next()
	}
	return lvalues, err
}

// ParseActualArgList
// For each actual argument in the argument list, generate code in ArgCode and Value in valueList
// Assumes the ( is consumed already
func ParseActualArgList(s *State, funcName string, arg1code string) (valueList []*ValueDef, err error) {
	parNo := 0
	if len(arg1code) > 0 {
		parNo++
		code.ArgCode = append(code.ArgCode, "")
		EmitComment("Argument " + strconv.Itoa(parNo) + "  for '" + funcName + "' n=" + strconv.Itoa(len(arg1code)))
		code.ArgCode = append(code.ArgCode, arg1code)
		code.ConsArgCode(2, false)
	}
	for { // each argument in the actual argument list
		parNo++
		if s.token == TOK_RPAR {
			break
		}
		// Parse the argument and save the type of the result in the value list
		if parNo > 1 {
			code.NewArgCode()
		}
		code.SetUndef()
		EmitComment("Argument " + strconv.Itoa(parNo) + " for '" + funcName + "'")
		values, err1 := ParseExpression(s)
		if err1 != nil {
			return nil, err1
		}
		valueList = append(valueList, values...)
		code.PushCleanupCode()
		value := values[0]
		if value.HasValue() {
			f := 0.0
			if value.Typ.Pt.IsInteger() || value.Typ.Pt.IsFloat() {
				f, err = StrToConst(value.StringValue)
				if err != nil && value.Typ.Pt != code.TYP_STRING && value.Typ.Pt != code.TYP_BOOL {
					return nil, fmt.Errorf("ParseActualArgList: invalid constant %s", value.StringValue)
				}
			}
			// Constants/literals are passed as pointers on the stack by EmitPushStringLit() or EmitPushConst() or PushFloat()
			if value.Typ.Pt == code.TYP_STRING {
				EmitPushStringLit(value.StringLitNo, "Actual argument nr "+strconv.Itoa(parNo)+" is string literal")
				EmitPushTos(parNo, funcName)
				if funcName == "printf" || funcName == "print" {
					EmitSkipLenCapForPrint()
				}
			} else if value.Typ.Pt.IsInteger() {
				EmitPushIntConst(int64(f), "")
				EmitPushTos(parNo, funcName)
			} else if value.Typ.Pt == code.TYP_BOOL {
				if value.StringValue == "0" {
					EmitPushIntConst(0, "")
				} else {
					EmitPushIntConst(1, "")
				}
				EmitPushTos(parNo, funcName)
			} else if value.Typ.Pt == code.TYP_F64 {
				EmitPushF64Lit(f)
				emit("push", "rax", "", "Push old tos in rax")
			} else if value.Typ.Pt == code.TYP_F32 {
				if funcName == "printf" || funcName == "print" {
					// Must convert to F64 for print/fprint
					EmitPushF64Lit(f)
				} else {
					EmitPushF32Lit(float32(f))
				}
				EmitFlushRax("")
			} else {
				// TODO: Handle other types
				return nil, fmt.Errorf("constant arguments of type %s is not yet handled", value.Typ.Pt.Name())
			}
		} else {
			if parNo == 1 && funcName == "print" {
				// Check that the first parameter is a constant string literal
				return nil, fmt.Errorf("print's first parameter must be a constant string")
			}
			EmitPushTos(parNo, funcName)
			if funcName == "printf" || funcName == "print" || funcName == "assert" && parNo > 1 {
				// We have a value on the stack (TOS). printf needs special handling.
				if value.Typ.Pt == code.TYP_STRING {
					EmitSkipLenCapForPrint()
					// If it was a local variable or a constant, we should not free it.
					// (The constant case has already been handled)
					// But if it was a function result, it can be a pointer to a literal.
					if value.IsTempObj {
						v := "   mov rax, rsp  ;  printf() cleanup arg " + strconv.Itoa(parNo) + "\n"
						v += "   add rax, rbx\n"
						v += "   sub rax, " + strconv.Itoa(parNo*8-8) + "\n"
						v += "   mov rax, [rax]\n"
						v += "   sub rax, 8\n" // The stack contains a C-string pointer, so adjust it back
						v += "   call _free_string\n\n"
						code.SetCleanupCode(v)
					}
				} else if value.Typ.Pt == code.TYP_F64 {
					EmitFlushRax("Float arg to printf")
				} else if value.Typ.Pt == code.TYP_F32 {
					EmitFlushRax("Float arg to printf")
					// Special case: Convert F32 to F64 for printf
					EmitConvertF32toF64()
				} else if value.Typ.Pt.IsInteger() {
					EmitFlushRax("Integer arg to printf")
				} else if value.Typ.Pt == code.TYP_STRUCT {
					EmitFlushRax("Struct field arg to printf")
				} else if value.Typ.Pt == code.TYP_PTR {
					EmitFlushRax("Ptr field arg to printf")
				} else if value.Typ.Pt == code.TYP_BOOL {
					EmitFlushRax("Bool arg to printf")
				} else {
					return nil, fmt.Errorf("printf arguments of type %s is not yet handled", value.Typ.Pt.Name())
				}
			} else {
				// We have a simple value on the stack. Just continue.
			}
		}
		if s.token != TOK_COMMA {
			break
		}
		s.next()
	}
	if s.token != TOK_RPAR {
		return nil, fmt.Errorf("expected right parenthesis but got %s", s.tokenString)
	}
	// Skip the final ")"
	s.next()
	return valueList, nil
}

// ParseFuncCall parses a function call and its arguments
// This is the only location where arguments are evaluated
// Assumes id and ( is already consumed
func ParseFuncCall(s *State, id string, returnSomething bool, arg1Value *ValueDef, arg1code string) ([]*ValueDef, error) {
	doFlush := code.AxIsTos()
	name := s.Mangle(id)
	s.currentFuncCall = id
	if FuncCount(id) == 0 && FuncCount(name) == 0 {
		return nil, fmt.Errorf("expected a function name, got: %s", id)
	}
	// Parse the argument list and push each arg
	// -------------------------------------------------------
	values, err := ParseActualArgList(s, id, arg1code)
	if err != nil {
		s.currentFuncCall = ""
		return nil, err
	}
	if len(arg1code) > 0 {
		values = slices.Insert(values, 0, arg1Value)
		code.PushCleanupCode()
	}
	f := FindFuncDefFromParList(id, TypeListVal(values), false)
	if f == nil {
		f = FindFuncDefFromParList(s.Mangle(id), TypeListVal(values), false)
	}
	if f == nil {
		return nil, fmt.Errorf("did not find function '%s'. Wrong parameters?", id)
	}

	for parNo, value := range values {
		// We have a heap object pointer on top of the stack. If the formal parameter is not "var",
		// and it is the result of a function call, then we have to free it after the call.
		// if !f.parameters[min(i, len(f.parameters))-1].IsInputType {
		// If it was a local variable or a constant, we should not free it.
		// TODO: Find a better way than checking for the names "cptr" and "lptr"
		if value.Typ.Pt == code.TYP_STRING && value.IsTempObj && id != "cptr" && id != "lptr" {
			lbl := code.NewLabel()
			str := "   mov rax, rsp   ; Cleanup args\n"
			str += fmt.Sprintf("   add rax,%d\n", parNo*8)
			str += "   mov rax, [rax]  ; Get pointer to content (string cap/len) on stack\n"
			str += "   mov rbx, [rax]  ; Get len/cap\n"
			str += "   shr rbx, 32\n"
			str += "   or rbx, rbx\n"
			str += "   jz .L" + strconv.Itoa(lbl) + "\n"
			str += fmt.Sprintf("   call _free_string   ; Call free arg %d of %s\n", parNo+1, id)
			str += ".L" + strconv.Itoa(lbl) + ":\n"
			code.SetCleanupCode(str)
		} else if value.Typ.Pt == code.TYP_STRUCT && value.IsTempObj {
			str := "   mov rax, rsp   ; Cleanup struct args\n"
			str += fmt.Sprintf("   add rax,%d\n", parNo*8)
			str += "   mov rax, [rax]  ; Get pointer to struct content\n"
			str += "   mov rcx, " + strconv.Itoa(value.Typ.StructSize) + "\n"
			str += fmt.Sprintf("   call _free_struct   ; Call free arg %d of %s\n", parNo+1, id)
			code.SetCleanupCode(str)
		}
	}

	// Check for correct argument types
	for i, v := range values {
		par := f.parameters[min(i, len(f.parameters)-1)]
		if !CanAssign(par.typ.Pt, v) && !strings.HasPrefix(id, "print") && par.typ.Pt != code.TYP_NONE &&
			!strings.HasPrefix(id, "assert") {
			return nil, fmt.Errorf("wrong type for parameter %d in %s", i+1, id)
		}
	}

	s.currentFuncCall = id
	nac := len(code.ArgCode)
	if len(values) == 0 && nac >= 1 && code.ArgCode[nac-1] == "" {
		code.ArgCode = code.ArgCode[0 : nac-1]
	}
	code.NewArgCode()
	if doFlush {
		code.SetAx()
		EmitFlushRax("Flush rax before function call")
	}
	if name == "cptr" {
		code.ConsArgCode(len(values)+1, true)
		emit("add", "qword [rsp]", "8", "inline code for cptr")
	} else {
		// Make space for return values. This code is added to the ArgCode stack.
		EmitAddToSp(len(f.returnTypes), "Make space for return values from "+f.name)

		if len(values) == 0 {
			code.ConsArgCode(2, true)
		} else {
			code.ConsArgCode(len(values)+1, true)
		}

		// Do actual call
		EmitCall(f.label, len(values), f.Builtin, f.VarArg)
		code.OutputCleanupCode(len(values))

		EmitAddToSp(-len(values), "Drop "+strconv.Itoa(len(values))+" arguments after call. ")
	}
	if code.LocalSp < 0 {
		return nil, fmt.Errorf("Stack underflow")
	}

	if !returnSomething && len(f.returnTypes) > 0 {
		return nil, fmt.Errorf("function returns values that are not handled")
	}
	if !returnSomething && len(f.returnTypes) == 0 {
		// The function call should be alone, so just continue
		s.currentFuncCall = ""
		return nil, nil
	}
	var results []*ValueDef
	for _, t := range f.returnTypes {
		results = append(results, &ValueDef{Typ: t, IsReturned: true, IsTempObj: t.Pt.IsObject()})
	}
	// Function results are on stack and not in RAX.
	code.SetSp()

	s.currentFuncCall = ""
	return results, nil
}

// ParseAssignOrCall - this might be the start of a lvalue list or a function call
// The first variable name is now in id. The current token may be '.' or '[' or an assignment token.
func ParseAssignOrCall(s *State, id string) error {
	// Expect a list of lvalues
	lvalues, err := ParseLvalueList(s, id)
	if err != nil {
		return err
	}
	if len(lvalues) == 0 {
		return nil
	}
	op := s.token
	if s.found(TOK_PLUS_PLUS) {
		err = GenerateAssignment(TOK_PLUS_ASSIGN, lvalues[0], &ValueDef{Typ: &U8Type, IsConst: true, StringValue: "1"})
	} else if s.found(TOK_MINUS_MINUS) {
		err = GenerateAssignment(TOK_MINUS_ASGN, lvalues[0], &ValueDef{Typ: &U8Type, IsConst: true, StringValue: "1"})
	} else if s.found(TOK_ASSIGN, TOK_PLUS_ASSIGN, TOK_MINUS_ASGN, TOK_MULT_ASGN, TOK_DIV_ASGN) {
		if len(lvalues) > 1 && op != TOK_ASSIGN {
			return fmt.Errorf("Can not have many lvalues for " + op.Name())
		}

		// Now parse the expression(s) to find the value(s)
		values, err := ParseExpressions(s)
		if err != nil {
			return err
		}
		if len(values) != len(lvalues) {
			return fmt.Errorf("expected %d values but got %d", len(lvalues), len(values))
		}
		if op != TOK_ASSIGN && len(lvalues) > 1 {
			return fmt.Errorf("can not use %s on more than one target", op.Name())
		}
		// Check that all values have a type.
		for _, value := range values {
			if value.Typ == nil {
				return fmt.Errorf("no type for \"%s\"", id)
			}
		}
		// Assign values to lvalues
		for i, value := range values {
			err = GenerateAssignment(op, lvalues[i], value)
			if err != nil {
				return err
			}
		}
		// Destroy local variables that are pointers (destructive read).
		for _, value := range values {
			if value.localVar != nil && op == TOK_ASSIGN && !value.IsIndirect {
				value.localVar.Destroyed = true
			}
		}
		code.ConsArgCode(len(code.ArgCode), false)
		code.OutputArgCode()
	} else {
		return fmt.Errorf("expected assignment, got \"%s\"", s.tokenString)
	}
	return err
}

func ParseTypeConversion(s *State, typ1 *TypeDef) (values []*ValueDef, err error) {
	// This is a type conversion. First parse value to convert
	if code.AxIsTos() {
		EmitPushAx("ParseTypeConversion")
		code.SetSp()
	}
	values, err = ParseExpression(s)
	if err != nil {
		return nil, err
	}
	value := values[0]
	if value.Typ == nil {
		var err error
		value.Typ, err = TypeFromConstValue(value)
		if err != nil {
			return nil, fmt.Errorf("type conversion with unknown type")
		}
	}

	if typ1.Pt.Size() == 8 && value.Typ.Pt == code.TYP_F64 {
		value.Typ = typ1
	} else if CanAssign(typ1.Pt, value) {
		value.Typ = typ1
	} else {
		err = fmt.Errorf("can not convert from %s to %s", value.Typ.Pt.Name(), typ1.Pt.Name())
	}
	if !s.found(TOK_RPAR) {
		return nil, fmt.Errorf("expected right parentheses")
	}
	return []*ValueDef{value}, err
}

// ParsePointer handles conversion of variable to a pointer to that variable
func ParsePointer(s *State, id string) (values []*ValueDef, err error) {
	if !s.found(TOK_LPAR) {
		return nil, fmt.Errorf("expected left parentheses")
	}
	if s.token != TOK_ID {
		return nil, fmt.Errorf("expected id after (")
	}
	id = s.tokenString
	s.next()
	if !s.found(TOK_RPAR) {
		return nil, fmt.Errorf("expected left parenthesis after 'ptr'")
	}
	v, ok := VarDefs[id]
	if !ok {
		return nil, fmt.Errorf("expected local variable, got %s", id)
	}
	ofs := v.Offset
	EmitGetAddrOfLocal(ofs)
	return []*ValueDef{&PtrValue}, nil
}

// ParseIndex will parse the expression inside [] after a local variable
// and leave the resulting address in TOS or as a constant in the returned value.
func ParseIndex(s *State) (value *ValueDef, err error) {
	values, err := ParseExpression(s)
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("expected 1 value but got %d", len(values))
	}
	return values[0], nil
}

// ParseLvalue handles a string of array or field references or postfix function call,  F.ex. a[14].f.r[i].
// Current token is either TOK_DOT or TOK_LBRACK when this function is called
// id is the first identifier in the postfix expression.
// The ValueDef returned can be either a constant, a local variable, or indirect (a pointer on the stack)
func ParseLvalue(s *State, id string) (*ValueDef, error) {
	lValue := VarDefs[id]
	if lValue == nil {
		// New local variable,we don't yet know the type, so just use nil
		lValue = AddLocalVar(s, id, nil)
		// NB: Actual size is not known. Allocation must be delayed to the time we set the type
		EmitAllocLocalVar("Assign stack space for " + id + " level=" + strconv.Itoa(s.BlockLevel))
	}
	value := &ValueDef{Typ: lValue.Typ, IsIndirect: false, Offset: lValue.Offset, localVar: lValue}
	for {
		if s.found(TOK_DOT) {
			if len(code.ArgCode) == 0 {
				code.NewArgCode()
				EmitComment("Argument on left side of dot")
			}
			// The previous item must have been a struct
			if value.Typ == nil {
				return nil, fmt.Errorf("missing type or missing import")
			}
			if value.Typ.Pt != code.TYP_STRUCT {
				return nil, fmt.Errorf("expected struct, got %s", value.Typ.Pt.Name())
			}
			// and the current id a field name in that struct or a function that matches
			if s.token != TOK_ID {
				return nil, fmt.Errorf("expected field name or function, got %s", s.tokenString)
			}
			fName := s.tokenString
			s.next()
			fieldType, isField := value.Typ.Fields[fName]
			if isField {
				if value.IsIndirect {
					EmitLoadTosIndirect(fieldType.Size(), fName) // rax=[rax]
				}
				// A struct field of "value"
				fieldOffset := value.Typ.Offsets[fName]
				name := "indirect"
				if value.localVar != nil {
					name = value.localVar.Name
				}
				EmitLoadField(value.Offset, value.IsIndirect, fieldOffset, name, fName)
				value = &ValueDef{Typ: fieldType, IsIndirect: true, Offset: value.Offset}
			} else if FuncCount(fName) > 0 {
				if !s.found(TOK_LPAR) {
					return nil, fmt.Errorf("expected '(' after function name '%s'", fName)
				}
				// Load arg 1
				if value.IsIndirect {
					_ = EmitLoadIndirectAx("rax", 8)
					EmitPushAx("")
				} else if value.localVar != nil {
					EmitLoad(value.localVar.Size(), value.localVar.Offset, "")
					EmitFlushRax("")
				}
				arg1code := code.ArgCode[len(code.ArgCode)-1]
				// Remove last
				code.ArgCode = code.ArgCode[0 : len(code.ArgCode)-1]
				code.SetUndef()
				v, err := ParseFuncCall(s, fName, true, value, arg1code)
				if err != nil {
					return nil, fmt.Errorf("'%s' is not a field or function for struct '%s'", fName, value.localVar.Name)
				}
				value = nil
				if len(v) > 0 {
					value = v[0]
				}
			} else {
				return nil, fmt.Errorf("%s is neither field name nor function", fName)
			}
		} else if s.found(TOK_LBRACK) {
			// It should be an array
			if value.Typ == nil || value.Typ.Pt != code.TYP_SLICE && value.Typ.Pt != code.TYP_STRING {
				return nil, fmt.Errorf("expected slice/array")
			}
			index, err := ParseIndex(s)
			if err != nil || index == nil {
				return nil, err
			}
			if !s.found(TOK_RBRACK) {
				return nil, fmt.Errorf("missing right bracket")
			}
			var size int
			if value.Typ.Pt == code.TYP_STRING {
				size = 1
			} else if value.Typ.Pt == code.TYP_SLICE {
				size = value.Typ.Element.Size()
			}
			f, err := StrToConst(index.StringValue)
			if value.IsIndirect && value.Typ.Pt == code.TYP_STRING && index.IsConst {
				EmitModifyConstIndexedCharIndirect(int(f))
				value.IsIndirect = true
			} else if value.Typ.Pt == code.TYP_STRING && index.IsConst {
				if value.Offset == 0 {
					return nil, fmt.Errorf("local var address is 0")
				}
				EmitModifyConstIndexedChar(value.Offset, int(f))
				value.IsIndirect = true
			} else if value.IsIndirect && value.Typ.Pt == code.TYP_STRING {
				EmitIndexedCharIndirect()
			} else if value.Typ.Pt == code.TYP_STRING {
				EmitAssertTosInRax("")
				EmitIndexedChar(value.Offset) // a[nd]=0x59
				value.IsIndirect = true
			} else if index.IsConst && value.localVar != nil && value.localVar.IsGlobal {
				EmitGlobalIndexedByConstValue(id, size, int(f))
			} else if value.localVar != nil && value.localVar.IsGlobal {
				EmitGlobalIndexedTosValue(value.localVar.Name, value.Typ.Element.Size())
				_ = EmitLoadIndirectAx("rax", size)
			} else if value.localVar != nil && index.IsConst {
				EmitIndexedVar(value.localVar.Offset, value.Typ.Element.Size(), int(f))
				value.IsIndirect = true
			} else if value.Typ.Pt == code.TYP_SLICE && index.IsConst {
				EmitModifyConstIndexedSlice(int(f), value.Typ.Element.Size(), s.returnLbl)
			} else {
				return nil, fmt.Errorf("invalid indexing")
			}
			if size == 1 {
				value.Typ = &U8Type
			} else if size >= 2 {
				value.Typ = value.Typ.Element
			}
		} else {
			break
		}
	}
	return value, nil
}

// HandleImportedName will check if the id is a package short-name
// If so, it will mangle the name with the package path
// Assumes the id is in s.TokenString
func HandleImportedName(s *State) (string, error) {
	id := s.tokenString
	s.next()
	p, ok := s.packages[id]
	if ok {
		if s.token != TOK_DOT {
			return "", fmt.Errorf("expected dot after package")
		}
		s.next()
		pkg := Packages[p]
		id = MangleFun(pkg.mangledName, s.tokenString)
		s.next()
	}
	return id, nil
}

// ParseVarOrFunc is called for a unary function or variable.
// Called when an identifier is encountered in an expression
// We now have s.token == TOK_ID
func ParseVarOrFunc(s *State) ([]*ValueDef, error) {
	id, err := HandleImportedName(s)
	if err != nil {
		return nil, err
	}
	// Handle the special keyword ptr used to convert var into pointer
	if id == "ptr" {
		return ParsePointer(s, id)
	}
	if s.found(TOK_LPAR) {
		// An ID followed by left parenthesis can be a type conversion or a function call
		name := s.Mangle(id)
		typ, ok := TypeDefs[id]
		if !ok {
			typ, ok = TypeDefs[name]
		}
		if ok {
			return ParseTypeConversion(s, typ)
		}
		return ParseFuncCall(s, id, true, nil, "")
	} else if s.token == TOK_LBRACK || s.token == TOK_DOT {
		// It is an array or a struct field. Handle them in a loop in ParseLvalue
		value, err := ParseLvalue(s, id)
		if err != nil {
			return nil, err
		}
		if value.IsIndirect {
			err := EmitLoadIndirectAx("rax", value.Typ.Pt.Size())
			if err != nil {
				return nil, err
			}
		}
		return []*ValueDef{value}, nil
	}
	// If none above, it is a simple variable
	localVar, ok := VarDefs[id]
	if localVar == nil {
		return nil, fmt.Errorf("expected local variable, got %s", id)
	}
	value := &ValueDef{Typ: localVar.Typ}
	if !ok {
		return nil, fmt.Errorf("did not find variable \"%s\"", id)
	}

	if localVar.IsGlobal {
		if localVar.Name == "err" {
			EmitLoadErr()
		} else if localVar.constValue != "" && localVar.Typ.Pt == code.TYP_STRING {
			value.StringValue = localVar.constValue
			value.StringLitNo = StringLitNo(localVar.constValue)
			value.IsConst = true
		} else if localVar.constValue != "" {
			value.StringValue = localVar.constValue
			value.IsConst = true
		} else if localVar.Typ.Pt.IsInteger() {
			EmitLoadGlobalVar(localVar.Name, localVar.Typ.Pt)
		} else if localVar.Typ.Pt == code.TYP_SLICE || localVar.Typ.Pt == code.TYP_STRING {
			EmitLoadGlobalPtr(localVar.Name)

		} else {
			return nil, fmt.Errorf("unsupported type for global variable \"%s\"", localVar.Name)
		}
	} else if localVar.Typ == nil {
		// New local variable without type
	} else if localVar.Typ.Pt.IsFloat() {
		EmitLoadFloat(localVar.Typ.Size(), localVar.Offset, localVar.Name)
	} else if localVar.Typ.Pt.IsInteger() {
		if localVar.Offset == 0 {
			return nil, fmt.Errorf("variable \"%s\" has zero offset", localVar.Name)
		}
		EmitLoad(localVar.Typ.Pt.Size(), localVar.Offset, "Load variable "+localVar.Name)
	} else {
		localVar.Destroyed = s.ParsingReturnValue
		value.localVar = localVar
		EmitLoad(localVar.Typ.Pt.Size(), localVar.Offset, "Load struct/string variable '"+localVar.Name+"'")
	}
	s.ParsingReturnValue = false
	return []*ValueDef{value}, nil
}

// ParseUnary will parse a parenthesis term, a number, a string, a function call
func ParseUnary(s *State) ([]*ValueDef, error) {
	var err error
	value := &ValueDef{}
	if s.token == TOK_ID {
		// An id can be either a variable or a function call. A func call must return one value
		var values []*ValueDef
		values, err = ParseVarOrFunc(s)
		if err != nil {
			return nil, err
		}
		return values, nil
	} else if s.token == TOK_LPAR {
		// Start of parenthesis term
		s.next()
		// EmitFlushRax("Begin parenthesis term")
		values, err2 := ParseExpression(s)
		if err2 != nil {
			return nil, err2
		}
		// EmitFlushRax("End parenthesis term")
		return values, Expect(s, TOK_RPAR)
	} else if s.token == TOK_NUM {
		value = &ValueDef{IsConst: true}
		value.StringValue = s.tokenString
		err = UpdateType(value)
		if err != nil {
			return nil, err
		}
		s.next()
	} else if s.token == TOK_CHAR {
		value = &ValueDef{IsConst: true}
		var num int64
		num, err = strconv.ParseInt(s.tokenString, 10, 64)
		// TODO Check range
		value.StringValue = strconv.Itoa(int(num))
		value.Typ = TypeDefs["U8"]
		s.next()
	} else if s.token == TOK_STRING {
		litNo := AddLiteral(s.tokenString)
		value.Typ = TypeDefs["String"]
		value.StringValue = s.tokenString
		value.StringLitNo = litNo
		value.IsConst = true
		s.next()
	} else if s.token == TOK_TRUE {
		value = &True
		s.next()
	} else if s.token == TOK_FALSE {
		value = &False
		s.next()
	} else if s.token == TOK_NOT {
		s.next()
		values, err2 := ParseExpression(s)
		if err2 != nil {
			return nil, err2
		}
		if len(values) != 1 {
			return nil, fmt.Errorf("after ! we expected 1 value but got %d", len(values))
		}
		if values[0].Typ.Pt != code.TYP_BOOL {
			return nil, fmt.Errorf("after ! we expected boolean value but got %v", values[0].Typ.Pt)
		}
		EmitNot()
		value = values[0]
	} else if s.token == TOK_NEW {
		s.next()
		if !s.found(TOK_LPAR) {
			return nil, fmt.Errorf("expected left parenthesis")
		}
		id, err := HandleImportedName(s)
		t, ok := TypeDefs[id]
		if !ok {
			return nil, fmt.Errorf("should have a predefined type, found %s", id)
		}
		value.Typ = t
		if t.Pt == code.TYP_STRUCT {
			EmitNewStruct(t)
			if !s.found(TOK_RPAR) {
				return nil, fmt.Errorf("expected right parenthesis")
			}
			return []*ValueDef{value}, err
		}

		if !s.found(TOK_COMMA) {
			return nil, fmt.Errorf("new must have a given capacity")
		}
		v, err1 := ParseExpression(s)
		if err1 != nil {
			return nil, err1
		}
		if v[0].IsConst {
			f, err2 := StrToConst(v[0].StringValue)
			if err2 != nil {
				return nil, fmt.Errorf("invalid integer value: %s", value.StringValue)
			}
			EmitPushIntConst(int64(f), "")
		}
		if t.Pt == code.TYP_STRING {
			EmitNewString() // Leaves pointer in rax
			if s.found(TOK_COMMA) {
				v, err = ParseExpression(s)
				if err != nil {
					return nil, err
				}
				if v[0].IsConst {
					f, err2 := StrToConst(v[0].StringValue)
					if err2 != nil {
						return nil, fmt.Errorf("invalid integer value: %s", value.StringValue)
					}
					EmitPushIntConst(int64(f), "Push size of string")
				}
				EmitSetStringLen()
				EmitPopAx("")
				emit("mov", "rax", "rsi", "")
			}
		} else if t.Pt == code.TYP_SLICE {
			EmitNewSlice(t.Element.Size())
		}
		if !s.found(TOK_RPAR) {
			return nil, fmt.Errorf("expected right parenthesis")
		}

	} else if s.token == TOK_MINUS {
		s.next()
		v, err3 := ParseUnary(s)
		if err3 != nil {
			return nil, err3
		}
		if len(v) != 1 {
			return nil, fmt.Errorf("unary minus on invalid value")
		}
		if v[0].IsConst {
			v[0].StringValue = "-" + v[0].StringValue
		} else if v[0].Typ.Pt == code.TYP_F64 {
			EmitNegateF64()
		} else if v[0].Typ.Pt == code.TYP_F32 {
			EmitNegateF32()
		} else {
			EmitNegate()
		}
		value = v[0]
	} else if s.token == TOK_SYSCALL {
		s.next()
		err = ParseSyscall(s)
		// Syscall always retunes a single value
		value.Typ = &U64Type
	} else if s.token == TOK_AND {
		value.Typ = &U64Type
		value.IsConst = false
		s.next()
		if s.token != TOK_ID {
			return nil, fmt.Errorf("expected ID after &, got %s", s.tokenString)
		}
		EmitPushAdr(s.tokenString)
		s.next()
	} else {
		return nil, fmt.Errorf("unexpected unary token %s", s.tokenString)
	}
	return []*ValueDef{value}, err
}

func ParseProd(s *State) ([]*ValueDef, error) {
	values1, err := ParseUnary(s)
	if err != nil {
		return nil, err
	}
	var values2 []*ValueDef
	for s.token == TOK_MULT || s.token == TOK_DIV || s.token == TOK_MOD || s.token == TOK_SHL || s.token == TOK_SHR || s.token == TOK_AND_NOT || s.token == TOK_AND {
		if len(values1) != 1 {
			return nil, fmt.Errorf("* and / can only operate on 1 value but got %d", len(values1))
		}
		op := s.token
		s.next()
		code.NewArgCode()
		values2, err = ParseUnary(s)
		if err != nil {
			return nil, err
		}
		if len(values2) != 1 {
			return nil, fmt.Errorf("* and / can only operate on 1 value but got %d", len(values2))
		}
		code.NewArgCode()
		values1[0], err = GenerateOp(op, values1[0], values2[0])
		code.ConsArgCode(3, false)
		if err != nil {
			return nil, err
		}
		values1[0].IsReturned = false
	}
	return values1, nil
}

func ParseSumTerm(s *State) ([]*ValueDef, error) {
	values1, err := ParseProd(s)
	if err != nil {
		return nil, err
	}
	if len(values1) == 0 {
		return nil, fmt.Errorf("no values returned from function")
	}
	err = UpdateType(values1[0])
	if err != nil {
		return nil, err
	}
	var values2 []*ValueDef
	if s.token == TOK_PLUS && values1[0].Typ.Pt == code.TYP_STRING {
		if len(values1) != 1 {
			return nil, fmt.Errorf("+ and - can only operate on 1 value but got %d", len(values1))
		}
		// Concatenation of two or more strings
		if values1[0].HasValue() {
			EmitPushConstString(values1[0].StringLitNo)
		}
		// Loop through all strings that are concatenated
		for s.token == TOK_PLUS {
			s.next()
			// ParseProd should push rax and leave new result in rax
			code.NewArgCode()
			values2, err = ParseProd(s)
			if err != nil {
				return nil, err
			}
			if values2[0].HasValue() {
				EmitPushStringLit(values2[0].StringLitNo, "Sum term push value2")
				values2[0].IsTempObj = false
			}
			if values2[0].Typ.Pt != code.TYP_STRING {
				return nil, fmt.Errorf("string can only be concatenated with another string")
			}
			code.NewArgCode()
			EmitConcat(values1[0].IsTempObj, values2[0].IsTempObj)
			code.ConsArgCode(3, false)
			values1[0] = &ValueDef{Typ: &StringType, IsTempObj: true}
		}
	}
	for s.token == TOK_PLUS || s.token == TOK_MINUS || s.token == TOK_OR || s.token == TOK_XOR {
		if len(values1) != 1 {
			return nil, fmt.Errorf("+ and - can only operate on 1 value but got %d", len(values1))
		}
		op := s.token
		s.next()
		code.NewArgCode()
		values2, err = ParseProd(s)
		if err != nil {
			return nil, err
		}
		code.NewArgCode()
		values1[0], err = GenerateOp(op, values1[0], values2[0])
		code.ConsArgCode(3, false)
		if err != nil {
			return nil, err
		}
		values1[0].IsReturned = false
	}
	return values1, nil
}

func ParseCompareTerm(s *State) ([]*ValueDef, error) {
	values1, err := ParseSumTerm(s)
	if err != nil {
		return nil, err
	}
	if s.token != TOK_LT && s.token != TOK_GT && s.token != TOK_EQ && s.token != TOK_GE && s.token != TOK_LE && s.token != TOK_NE {
		// Not a compare operation, return value1 immediately
		return values1, nil
	}
	values1[0].IsReturned = false
	op := s.token
	s.next()
	code.NewArgCode()
	values2, err := ParseSumTerm(s)
	if err != nil {
		return nil, err
	}
	code.NewArgCode()
	values1[0], err = GenerateOp(op, values1[0], values2[0])
	code.ConsArgCode(3, false)
	if err != nil {
		return nil, err
	}
	return values1, err
}

func LogTerm(s *State, results []*ValueDef) error {
	if len(results) != 1 {
		return fmt.Errorf("operator || can only operate on 1 value but got %d", len(results))
	}
	if results[0].IsConst {
		EmitLoadBool(results[0].StringValue)
	}
	results[0].IsReturned = false
	if results[0].Typ.Pt != code.TYP_BOOL {
		return fmt.Errorf("%s requires boolean operands", s.tokenString)
	}
	s.next()
	return nil
}

func ParseLogAnd(s *State) ([]*ValueDef, error) {
	results, err := ParseCompareTerm(s)
	if err != nil {
		return nil, err
	}
	endLabel := 0
	for s.token == TOK_LOG_AND {
		if endLabel == 0 {
			endLabel = code.NewLabel()
		}
		err = LogTerm(s, results)
		if err != nil {
			return nil, err
		}
		EmitJumpFalse("al", endLabel, "")
		values2, err2 := ParseCompareTerm(s)
		if err2 != nil {
			return nil, err2
		}
		if values2[0].Typ.Pt != code.TYP_BOOL {
			return nil, fmt.Errorf("%s requires boolean operands", s.tokenString)
		}
	}
	if endLabel != 0 {
		EmitLabel(endLabel, "")
	}
	return results, nil
}

func ParseExpression(s *State) ([]*ValueDef, error) {
	results, err := ParseLogAnd(s)
	if err != nil {
		return nil, err
	}
	endLabel := 0
	for s.token == TOK_LOG_OR {
		if endLabel == 0 {
			endLabel = code.NewLabel()
		}
		err = LogTerm(s, results)
		if err != nil {
			return nil, err
		}
		EmitJumpTrue("al", endLabel, "")
		values2, err2 := ParseLogAnd(s)
		if err2 != nil {
			return nil, err2
		}
		if values2[0].Typ.Pt != code.TYP_BOOL {
			return nil, fmt.Errorf("%s requires boolean operands", s.tokenString)
		}
	}
	if endLabel != 0 {
		EmitLabel(endLabel, "")
	}
	if results[0].Typ == nil {
		return nil, fmt.Errorf("value.type is nil - internal error 2")
	}
	return results, nil
}

// ParseExpressions will parse either a comma separated list of values,
// or a function call returning potentially many values.
// It is called from the ParseAssignOrCall() function
func ParseExpressions(s *State) ([]*ValueDef, error) {
	var values []*ValueDef
	code.NewArgCode()
	n := 0
	for {
		n++
		code.SetUndef()
		v, err := ParseExpression(s)
		if err != nil {
			return nil, err
		}
		values = append(values, v...)
		if !s.found(TOK_COMMA) {
			break
		}
		code.NewArgCode()
	}
	code.ConsArgCode(n, false)
	return values, nil
}

// ParseBlock assumes that { has been consumed (by s.found())
func ParseBlock(s *State, isTrue bool) error {
	if isTrue {
		code.NoCode++
	}
	if len(code.ArgCode) > 0 {
		panic("ParseBlock: ArgCode was not empty")
	}
	s.BlockLevel++
	slog.Debug("ParseBlock: Increase BlockLevel", "BlockLevel", s.BlockLevel)
	err := ParseStatements(s)
	if err != nil {
		return err
	}
	err = FreeBlockVars(s, s.BlockLevel, "ParseBlock")
	if err != nil {
		return err
	}
	s.BlockLevel--
	slog.Debug("ParseBlock: Decrease BlockLevel", "BlockLevel", s.BlockLevel)
	s.HasReturned = false
	if isTrue {
		code.NoCode--
		if code.NoCode < 0 {
			panic("negative noCode")
		}
	}
	return nil
}

// ParseColonQmark will parse the code after '?' or ':'
func ParseColonQmark(s *State, value *ValueDef) (err error) {
	L1, L2 := 0, 0
	oldHasReturned := s.HasReturned
	if !value.HasValue() {
		L1 = code.NewLabel()
		EmitAssertTosInRax("Pop TOS into rax before assignment")
		EmitJumpFalse("al", L1, "Skip block 1 if false")
	}

	// Parse stm1 in if cond ? stm1 : stm2
	err = ParseStatement(s)
	if err != nil {
		return err
	}

	if s.found(TOK_COLON) {
		if !s.HasReturned && !value.HasValue() {
			L2 = code.NewLabel()
			EmitJump(L2, "")
		}
		EmitLabel(L1, "")
		// Parse stm2 in if cond ? stm1 : stm2
		err = ParseStatement(s)
		if err != nil {
			return err
		}
		if !s.HasReturned && !value.HasValue() {
			EmitLabel(L2, "")
		}
	} else {
		EmitLabel(L1, "")
	}
	s.HasReturned = oldHasReturned
	return nil
}

// ParseIfElse will parse the code after "if cond {"
func ParseIfElse(s *State, value *ValueDef) error {
	L1, L2 := 0, 0
	s.next()
	if !value.HasValue() {
		L1 = code.NewLabel()
		EmitAssertTosInRax("Pop TOS into rax before assignment")
		EmitJumpFalse("al", L1, "Skip block 1 if false")
	}

	// Parse stm1 in "if cond { stm1 } ..."
	err := ParseBlock(s, value.IsTrue())
	if err != nil {
		return err
	}

	if !s.found(TOK_RBRACE) {
		return fmt.Errorf("expected } after if clause, but got %s", s.tokenString)
	}

	for s.found(TOK_ELSE) {
		s.tokenString = "else " + s.tokenString
		s.CollectNextLine()
		code.EmitLineNo(s.currentLine)

		if !s.HasReturned && !value.HasValue() {
			L2 = code.NewLabel()
			EmitJump(L2, "Skip else block")
		}
		EmitLabel(L1, "")
		L1 = 0
		if s.token == TOK_IF {
			s.next()
			if len(code.ArgCode) > 0 {
				panic("ParseIfElse has len(ArgCode)>0")
			}
			code.NewArgCode()
			values, err := ParseExpression(s)
			if err != nil {
				return err
			}
			code.OutputArgCode()
			if len(values) != 1 {
				return fmt.Errorf("expected one value")
			}
			if len(code.ArgCode) > 0 {
				panic("ParseIfElse has len(ArgCode)>0")
			}
			if value.Typ.Pt != code.TYP_BOOL {
				return fmt.Errorf("expected boolean but got %s", code.PrimaryTypeNames[value.Typ.Pt])
			}
			// Remove returned value from stack
			EmitAssertTosInRax("")
			L1 = code.NewLabel()
			EmitJumpFalse("al", L1, "jump if condition was false")
			if !s.found(TOK_LBRACE) {
				return fmt.Errorf("expected { after if but got %s", s.tokenString)
			}
			// Parsing 'else if' statements
			err = ParseBlock(s, value.IsFalse())
			if err != nil {
				return err
			}
			if !s.HasReturned {
				EmitJump(L2, "jump to end of else block")
			}
			if s.token != TOK_RBRACE {
				return fmt.Errorf("expected } after if clause, but got %s", s.tokenString)
			}
			if L2 != 0 {
				EmitLabel(L2, "Skipped else block")
				L2 = 0
			}
			s.next()
		} else if s.found(TOK_LBRACE) {
			// Else without if
			err = ParseBlock(s, value.IsFalse())
			if err != nil {
				return err
			}
			if s.token != TOK_RBRACE {
				return fmt.Errorf("expected } after else clause, but got %s", s.tokenString)
			}
			s.next()
		} else {
			// Else without {
			return fmt.Errorf("expected { after else but got %s", s.tokenString)
		}
	}
	if L1 != 0 {
		EmitLabel(L1, "")
	}
	if L2 != 0 {
		EmitLabel(L2, "")
	}
	return nil
}

func ParseIf(s *State) error {
	s.next()
	code.NewArgCode()
	// Parse the if condition
	values, err := ParseExpression(s)
	if err != nil {
		return err
	}
	if len(values) != 1 {
		return fmt.Errorf("expected one value")
	}
	if values[0].Typ.Pt != code.TYP_BOOL {
		return fmt.Errorf("expected boolean but got %s", code.PrimaryTypeNames[values[0].Typ.Pt])
	}
	code.OutputArgCode()
	if s.found(TOK_COLON) || s.found(TOK_QMARK) {
		return ParseColonQmark(s, values[0])
	} else if s.token == TOK_LBRACE {
		return ParseIfElse(s, values[0])
	}
	return fmt.Errorf("expected {, ? or : but got %s", s.token.Name())
}

func FreeStruct(t *TypeDef) error {
	EmitComment("FreeStruct: free struct " + t.Name())
	for i, f := range t.Fields {
		if f.Pt != code.TYP_STRUCT && f.Pt != code.TYP_SLICE && f.Pt != code.TYP_STRING {
			continue
		}
		ofs := t.Offsets[i]
		code.SetUndef()
		EmitLoadWithOffset(ofs, "Free struct field '"+i+"' of type "+f.Name())
		lbl := code.NewLabel()
		// Check that pointer is not null
		EmitJumpFalse("rax", lbl, "")
		if f.Pt == code.TYP_STRUCT {
			err := FreeStruct(f)
			if err != nil {
				return err
			}
		} else if f.Pt == code.TYP_SLICE {
			if f.Element == nil {
				return fmt.Errorf("struct with zero element size for '%s'", f.Name())
			}
			EmitFreeSlice(f)
		} else if f.Pt == code.TYP_STRING {
			EmitFreeString(i)
		}
		EmitLabel(lbl, "")
		EmitPopAx("")
	}
	EmitFreeStruct(t.StructSize, "Now free the struct "+t.Name()+" itself")
	return nil
}

func ParseFuncDef(s *State) error {
	var f *FuncDef
	slog.Debug("ParseFuncDef: Increase BlockLevel", "BlockLevel", s.BlockLevel)
	s.BlockLevel++
	startLevel := s.BlockLevel
	isCallback := s.tokenString == "callback"
	s.next()
	code.LocalSp = 0
	if s.token != TOK_ID {
		return fmt.Errorf("expected function name but got %s", s.tokenString)
	}
	VarReset()
	fun := s.Mangle(s.tokenString)
	n := FuncCount(fun)
	s.next()
	if s.token != TOK_LPAR {
		return fmt.Errorf("expected left parenthesis but got %s", s.tokenString)
	}
	s.next()
	parList, err := ParseFormalArgList(s)
	if err != nil {
		return err
	}
	code.SetUndef()
	// Parse the return type list of the function, if any
	var returnList []*TypeDef
	if !s.found(TOK_LBRACE) {
		expectRpar := s.found(TOK_LPAR)
		for {
			ft, err := ParseType(s)
			if err != nil {
				return err
			}
			returnList = append(returnList, ft)
			if !s.found(TOK_COMMA) {
				break
			}
		}
		if expectRpar && !s.found(TOK_RPAR) {
			return fmt.Errorf("expected ) but got %s", s.tokenString)
		}
		if !s.found(TOK_LBRACE) {
			return fmt.Errorf("expected { but got %s", s.tokenString)
		}
	}
	f, err = AddFunc(fun, TypeListVar(parList), returnList, false, false, code.NoCode == 0)
	s.currentFuncDef = f
	if fun == "main" {
		EmitFunctionPrologue("main")
	} else if isCallback {
		EmitCallbackPrologue(fun, len(s.currentFuncDef.parameters))
	} else {
		EmitFunctionPrologue(fun + "_" + strconv.Itoa(n+1))
	}

	if err != nil {
		return err
	}
	f.Extern = s.ScanPkg
	s.returnLbl = code.NewLabel()
	s.currentFuncDef = f
	slog.Debug(".")
	slog.Debug("--- Start of function", "Func", s.currentFuncDef.name, "Line", code.LineNum, "BlockLevel", s.BlockLevel)
	// Now parse all the statements in the function
	err = ParseStatements(s)
	if err != nil {
		return err
	}

	// After all the statements in the function, we must have a right-brace "}".
	if s.token != TOK_RBRACE {
		return fmt.Errorf("function definition expected ending '}' but got %s", s.tokenString)
	}

	if f.name == "main" {
		EmitComment("--------------------------------------------")
	}
	EmitLabel(s.returnLbl, "Return label for "+f.name)
	// Free local variables that have objects on the heap, if any
	mustFree := false
	for _, v := range VarDefs {
		if v.Typ == nil {
			return fmt.Errorf("variable %s must have a type", v.Name)
		}
		if !v.Destroyed && (v.Typ.Pt == code.TYP_STRING || v.Typ.Pt == code.TYP_STRUCT || v.Typ.Pt == code.TYP_SLICE) {
			mustFree = true
		}
	}

	if mustFree {
		// Save ax because it might contain the returned value of the current function definition
		EmitPushAx("Save rax before freeing local variables from " + fun)
		for _, v := range VarDefs {
			if v.Destroyed || v.IsArg {
				continue
			}
			code.SetSp()
			// DeleteLocalVar(s, v.Name)
		}
		EmitPopAx("Restore rax after freeing local variables")
	}
	// Free local variables on the stack
	err = FreeBlockVars(s, 1, "free local variables at end of function "+s.currentFuncDef.name)
	if err != nil {
		return err
	}
	EmitEpilogue(f.name, isCallback, len(s.currentFuncDef.parameters))
	if code.LocalSp != 0 {
		fmt.Printf("Stack error - localstack=%d\n", code.LocalSp)
		code.ConsArgCode(len(code.ArgCode), true)
		code.OutputArgCode()
		EmitComment("Stack error - localstack=" + strconv.Itoa(code.LocalSp))
		return fmt.Errorf("Stack error at end of function '%s',  localstack=%d", fun, code.LocalSp)
	}
	code.OutputArgCode()
	s.next()
	slog.Debug("--- End of function", "Func", s.currentFuncDef.name, "Line", code.LineNum, "BlockLevel", s.BlockLevel)
	if s.CommentLevel > 0 {
		return fmt.Errorf("missing end of comment")
	}
	if startLevel != s.BlockLevel {
		return fmt.Errorf("Block level wrong on exit from " + fun)
	}

	s.BlockLevel--
	slog.Debug("ParseFuncDef: Increase BlockLevel", "BlockLevel", s.BlockLevel)

	if !s.HasReturned && s.currentFuncDef.name != "main" && !s.ScanPkg && len(s.currentFuncDef.returnTypes) > 0 {
		return fmt.Errorf("missing return statement")
	}
	s.currentFuncDef = nil
	return nil
}

func ParseTypeDef(s *State) error {
	t := TypeDef{}
	if s.token != TOK_ID {
		return fmt.Errorf("expected id but got %s", s.tokenString)
	}
	id := s.tokenString
	if strings.Contains(id, SepChar) {
		t.Extern = true
	} else if s.tokenString[0] > 'Z' {
		return fmt.Errorf("all types must start with uppercase, got %s", s.tokenString)
	}
	s.next()
	if !s.found(TOK_ASSIGN) {
		return fmt.Errorf("expected '=' but got %s", s.tokenString)
	}
	typ, err := ParseType(s)
	if err != nil {
		return err
	}
	t.TypeName = s.Mangle(id)
	t.Element = typ.Element
	t.Fields = make(map[string]*TypeDef)
	for k, f := range typ.Fields {
		t.Fields[k] = f
	}
	t.Offsets = make(map[string]int)
	for k, o := range typ.Offsets {
		t.Offsets[k] = o
	}
	t.Pt = typ.Pt
	t.Builtin = false
	t.StructSize = typ.StructSize
	AddType(id, &t)
	return nil
}

func ParseTypeDefs(s *State) error {
	var err error
	if s.found(TOK_LPAR) {
		for !s.found(TOK_RPAR) {
			err = ParseTypeDef(s)
			if err != nil {
				break
			}
		}
	} else {
		err = ParseTypeDef(s)
	}
	return err
}

func ParseConsts(s *State) error {
	var err error
	if s.token == TOK_LPAR {
		s.next()
		for s.token != TOK_RPAR {
			err = ParseConst(s)
			if err != nil {
				break
			}
		}
		s.next()
	} else {
		err = ParseConst(s)
	}
	return err
}

func ParseOnces(s *State) error {
	var err error
	if s.token == TOK_LPAR {
		s.next()
		for s.token != TOK_RPAR {
			err = ParseOnce(s)
			if err != nil {
				break
			}
		}
		s.next()
	} else {
		err = ParseOnce(s)
	}
	return err
}

func ParseSliceLiteral(s *State, id string, typ *TypeDef) error {
	s.next()
	lit := new(SliceLit)
	lit.name = id
	for {
		if s.token == TOK_RBRACE {
			break
		}
		hasUnaryMinus := false
		if s.token == TOK_MINUS {
			hasUnaryMinus = true
			s.next()
		}
		if typ.Element == nil {
			return fmt.Errorf("element type of slice literal is nil")
		}
		if typ.Element.Pt.IsInteger() {
			if typ.Element.Pt == code.TYP_U64 {
				if hasUnaryMinus {
					return fmt.Errorf("unsigned integer can not have minus sign")
				}
				num, err := strconv.ParseUint(s.tokenString, 0, 64)
				if err != nil {
					x, err2 := strconv.ParseFloat(s.tokenString, 64)
					if err2 != nil || strings.Contains(s.tokenString, ".") {
						return fmt.Errorf("failed to parse integer value: %s", s.tokenString)
					}
					num = uint64(x)
				}
				lit.UintValues = append(lit.UintValues, num)
			} else {
				num, err := strconv.ParseInt(s.tokenString, 0, 64)
				if err != nil {
					return fmt.Errorf("invalid integer: %s", s.tokenString)
				}
				if hasUnaryMinus {
					num = -num
				}
				lit.IntValues = append(lit.IntValues, num)
			}
		} else if typ.Element.Pt.IsFloat() {
			num, err := strconv.ParseFloat(s.tokenString, 64)
			if err != nil {
				return fmt.Errorf("failed to parse float value: %s", s.tokenString)
			}
			if hasUnaryMinus {
				lit.FloatValues = append(lit.FloatValues, -num)
			} else {
				lit.FloatValues = append(lit.FloatValues, num)
			}
		} else if typ.Element.Pt == code.TYP_STRING {
			str := s.tokenString
			n := AddLiteral(str)
			lit.StringValues = append(lit.StringValues, n)
		} else {
			return fmt.Errorf("slice literal with wrong element type")
		}
		s.next()
		if !s.found(TOK_COMMA) {
			break
		}
	}
	lit.count = len(lit.IntValues) + len(lit.FloatValues) + len(lit.UintValues)
	lit.size = typ.Element.Pt.Size()
	SliceLiteralDefs = append(SliceLiteralDefs, lit)
	return nil
}

func ParseConstValue(s *State) (*ValueDef, error) {
	isNeg := false
	if s.token == TOK_MINUS {
		s.next()
		isNeg = true
	}
	v, err := ParseExpression(s)
	if isNeg {
		v[0].StringValue = "-" + v[0].StringValue
	}
	if err != nil {
		return nil, err
	}
	if !v[0].IsConst {
		return nil, fmt.Errorf("expression was not constant")
	}
	code.ArgCode = nil
	return v[0], nil
}

func ParseOnce(s *State) error {
	if s.token != TOK_ID {
		return fmt.Errorf("expected id but got %s", s.tokenString)
	}
	id := s.tokenString
	s.next()
	// Now we should have a type name
	typ, ok := TypeDefs[s.tokenString]
	if !ok {
		return fmt.Errorf("expected type but got %s", s.tokenString)
	}
	s.next()

	_, err := AddGlobalOnce(s, id, typ)

	return err
}

// ParseConst parses a const definition. It can either be
// a const name with type, a const name without type (iota sequence)
func ParseConst(s *State) error {
	if s.token != TOK_ID {
		return fmt.Errorf("expected id but got %s", s.tokenString)
	}
	id := s.tokenString
	s.next()
	// Now we should either have a type name, an equal sign or the next constant name
	if s.token == TOK_ASSIGN {
		// Const without type, like "const x=1"
		s.next()
		val, err := ParseConstValue(s)
		if err != nil {
			return err
		}
		t, err := TypeFromConstValue(val)
		if err != nil {
			return err
		}
		val.Typ = t
		v, err := AddGlobalConst(s, id, t)
		if err != nil {
			return err
		}
		v.constValue = val.StringValue
		LastGlobalConstValue = val.StringValue
	} else {
		typ, ok := TypeDefs[s.tokenString]
		if ok {
			// Valid type found. We have const with type. Should have equal sign now
			s.next()
			if s.token != TOK_ASSIGN {
				return fmt.Errorf("expected equal sign but got %s", s.tokenString)
			}
			s.next()
			if s.token == TOK_LBRACE {
				_, err := AddGlobalConst(s, id, typ)
				err = ParseSliceLiteral(s, id, typ)
				if err != nil {
					return err
				}
				s.next()
			} else {
				val, err := ParseConstValue(s)
				if err != nil {
					return err
				}
				val.Typ = typ
				v, err := AddGlobalConst(s, id, typ)
				if err != nil {
					return err
				}
				v.constValue = val.StringValue
				LastGlobalConstValue = val.StringValue
				LastGlobalConstType = typ
			}
		} else if LastGlobalConstType != nil && LastGlobalConstType.Pt.IsInteger() {
			// It was a const name without type. Treat it as an iota const if it was an integer
			v, err := AddGlobalConst(s, id, LastGlobalConstType)
			if err != nil {
				return err
			}
			x, err3 := strconv.Atoi(LastGlobalConstValue)
			if err3 != nil {
				return err3
			}
			x = x + 1
			LastGlobalConstValue = strconv.Itoa(x)
			v.constValue = LastGlobalConstValue
		} else {
			return fmt.Errorf("wrong type definition")
		}
	}
	return nil
}

func ParseAppend(s *State) error {
	if !s.found(TOK_LPAR) {
		return fmt.Errorf("expected left parenthesis")
	}
	id := s.tokenString
	s.next()
	v, err := ParseLvalue(s, id)
	if err != nil {
		return err
	}
	if v.Typ == nil {
		return fmt.Errorf("first parameter to append must exis, could not find '%s'", id)
	}
	// TODO Load value
	code.OutputArgCode()
	if err != nil {
		return err
	}
	if v.Typ.Pt != code.TYP_SLICE {
		return fmt.Errorf("first argument to append must be a slice")
	}
	if !v.IsIndirect {
		emit("lea", "rax", BpRel(v.Offset), "")
	}
	if !s.found(TOK_COMMA) {
		return fmt.Errorf("expected comma, got %s", s.tokenString)
	}
	length := v.Typ.Element.Size()
	ft := v.Typ.Element.Pt
	// rax is now a pointer to the slice.
	EmitStartAppend(length)
	n := 0
	for {
		n++
		value, err := ParseExpression(s)
		if err != nil {
			return err
		}
		if !CanAssign(ft, value[0]) {
			return fmt.Errorf("invalid type for append argument %d", n)
		}
		if value[0].IsConst && value[0].Typ.Pt.IsInteger() {
			intValue, err2 := StrToConst(value[0].StringValue)
			if err2 != nil {
				return fmt.Errorf("invalid integer value: %s", value[0].StringValue)
			}
			EmitPushIntConst(int64(intValue), "")
		} else if value[0].IsConst && ft == code.TYP_F64 {
			f, err2 := StrToConst(value[0].StringValue)
			if err2 != nil {
				return fmt.Errorf("invalid float value: %s", value[0].StringValue)
			}
			EmitPushF64Lit(float64(f))
		} else if value[0].IsConst && ft == code.TYP_F32 {
			f, err2 := StrToConst(value[0].StringValue)
			if err2 != nil {
				return fmt.Errorf("invalid float value: %s", value[0].StringValue)
			}
			EmitPushF32Lit(float32(f))
		} else {
			EmitAssertTosInRax("")
		}
		EmitDoAppend(length)
		if s.token == TOK_RPAR {
			s.next()
			break
		}
		if !s.found(TOK_COMMA) {
			return fmt.Errorf("expected comma or right parenthesis, got %s", s.tokenString)
		}
		code.ConsArgCode(10, false)
		code.OutputArgCode()
	}
	code.ConsArgCode(10, false)
	code.OutputArgCode()
	// Add n to length
	EmitUpdateAppendLength(n)
	return nil
}

func ParseSyscall(s *State) error {
	if !s.found(TOK_LPAR) {
		return fmt.Errorf("expected left parenthesis after 'call'")
	}
	id := s.tokenString
	v, ok := VarDefs[id]
	if !ok {
		// It is an external id from a linked *.lib file
		AddExternal(id)
	}
	s.next()
	if s.token == TOK_COMMA {
		s.next()
	}
	if s.token != TOK_RPAR {
		code.NewArgCode()
	}
	values, err := ParseActualArgList(s, "syscall", "")
	if err != nil {
		return err
	}
	argNo := len(values)

	// Make space for return values. This code is added to the ArgCode stack.
	code.NewArgCode()
	EmitAddToSp(1, "Make space for return value from syscall")
	code.ConsArgCode(argNo+1, true)
	if ok && v.IsGlobal {
		emit("mov", "rdi", "["+v.Name+"]", "Load global function pointer")
	} else if ok {
		emit("mov", "rdi", BpRel(v.Offset), "Syscall function address")
	} else {
		emit("mov", "rdi", id, "Syscall function address")
	}
	emit("mov", "rbx", strconv.Itoa(argNo*8), "")
	emit("call", "_syscall", "", "Result in rax")
	emit("add", "rsp", strconv.Itoa(argNo*8+8), " Drop arguments")
	code.SetAx()

	if len(values) == 0 {
		code.ConsArgCode(2, true)
	} else {
		code.ConsArgCode(len(values)+1, true)
	}

	return nil
}
