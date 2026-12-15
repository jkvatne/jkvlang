package main

import (
	"fmt"
	"log/slog"
	"strconv"

	"github.com/jkvatne/jkv/code"
)

// ParseOnFail will return immediately with the error from the previous call
func ParseOnFail(s *State) error {
	s.next()
	if len(s.currentFuncDef.returnTypes) == 0 {
		// Jump to exit
		EmitJumpOnNoError(s.returnLbl)
	} else {
		EmitComment("Check err and handle it")
		// Evaluate statemend after onfail
		lbl := code.NewLabel()
		EmitJumpOnNoError(lbl)
		err := ParseStatement(s)
		s.HasReturned = false
		if err != nil {
			return err
		}
		EmitLabel(lbl, "")
	}
	return nil
}

func ParseFail(s *State) error {
	if !s.found(TOK_LPAR) {
		return fmt.Errorf("expected '(' after 'fail'")
	}
	if s.token == TOK_ID {
		id := s.tokenString
		s.next()
		v := VarDefs[id]
		if v != nil && v.Typ.Pt.IsInteger() {
			EmitJump(s.returnLbl, "Failed with const var="+strconv.Itoa(1))
		} else {
			return fmt.Errorf("fail() needs an integer argument")
		}
	} else if s.token == TOK_NUM {
		EmitStoreErr(s.tokenString)
		EmitJump(s.returnLbl, "Failed with const")
		s.next()
	} else if s.token == TOK_STRING {
		lit := AddLiteral(s.tokenString)
		EmitStringErr(lit)
		EmitJump(s.returnLbl, "Failed with const")
		s.next()
	}
	if !s.found(TOK_RPAR) {
		return fmt.Errorf("expected ')' after 'fail'")
	}
	return nil
}

func ParseReturn(s *State) error {
	f := s.currentFuncDef
	if len(code.ArgCode) > 0 {
		panic("ArgCode was not empty")
	}
	i := 0
	if len(f.returnTypes) > 0 {
		for {
			code.NewArgCode()
			s.ParsingReturnValue = true
			values, err := ParseExpression(s)
			if err != nil {
				return err
			}
			for _, v := range values {
				if !CanAssign(f.returnTypes[i].Pt, v) {
					return fmt.Errorf("returns wrong type")
				}
				if v.IsConst {
					if v.Typ.Pt.IsFloat() {
						fv, err2 := StrToConst(v.StringValue)
						if err2 != nil {
							return err2
						}
						EmitPushIntConst(int64(fv), "Returned const value number "+strconv.Itoa(i))
					} else if v.Typ.Pt.IsInteger() {
						fv, err2 := StrToConst(v.StringValue)
						if err2 != nil {
							return err2
						}
						EmitPushIntConst(int64(fv), "Returned const value number "+strconv.Itoa(i))
					} else if v.Typ.Pt == code.TYP_STRING {
						EmitPushStringLit(v.StringLitNo, "Returned string lit number "+strconv.Itoa(i))
					} else if v.Typ.Pt == code.TYP_BOOL {
						b := 0
						if v.StringValue == "true" || v.StringValue != "false" && v.StringValue != "0" {
							b = 1
						}
						EmitPushIntConst(int64(b), "Bool const")
					} else {
						panic("Not implemented")
					}

				}
				// Save returned value into reserved slot before BP.
				EmitStoreBpOfs(len(f.parameters)+2+i, "Save returned value nr "+strconv.Itoa(i+1))
				code.SetSp()
				i++
			}
			if !s.found(TOK_COMMA) {
				break
			}
		}
		if len(f.returnTypes) != i {
			return fmt.Errorf("expected %d returns but got %d", len(f.returnTypes), i)
		}
	}
	code.ConsArgCode(i, false)
	code.OutputArgCode()
	s.HasReturned = true
	s.ParsingReturnValue = false
	if s.LoopLevel() >= 1 {
		err := FreeBlockVars(s, s.BlockLevel, " before return jump")
		if err != nil {
			return err
		}
		emit("mov", "r15", "2", "ParseReturn signal exit from function")
		EmitJump(s.GetLoopExitLabel(), "Return: Jump to end of loop")
	}
	EmitJump(s.returnLbl, "Return")
	return nil
}

// ParseStatement will parse the statements inside a {} block or similar.
// returned is true if the statement emitted a return instruction
func ParseStatement(s *State) (err error) {
	if s.HasReturned {
		return fmt.Errorf("statement already has returned or function has no returned values")
	}
	if len(code.ArgCode) > 0 {
		return fmt.Errorf("ArgCode was not empty on line %d\n", code.LineNum)
	}
	switch s.token {
	case TOK_ID:
		id := s.tokenString
		s.next()
		if s.found(TOK_LPAR) {
			code.NewArgCode()
			values, err1 := ParseFuncCall(s, id, false, nil, "")
			if err1 != nil {
				return err1
			}
			if len(values) > 0 {
				return fmt.Errorf("function '%s' has returns a value that is never used", id)
			}
		} else {
			err = ParseAssignOrCall(s, id)
			if err != nil {
				return err
			}
		}
		code.OutputArgCode()
		// Handle error returned from function.
		if s.token == TOK_ELSE || s.token == TOK_ONFAIL {
			s.next()
			lbl := code.NewLabel()
			EmitJumpOnError(lbl)
			s.BlockLevel++
			slog.Debug("Block: increase BlockLevel", "BlockLevel", s.BlockLevel)
			err = ParseStatement(s)
			s.HasReturned = false
			s.BlockLevel--
			slog.Debug("Block: decrease BlockLevel", "BlockLevel", s.BlockLevel)
			EmitLabel(lbl, "")
		}
	case TOK_RETURN:
		s.next()
		err = ParseReturn(s)
	case TOK_IF:
		err = ParseIf(s)
	case TOK_SEMICOLON:
		// Ignore
		s.next()
	case TOK_TYPE:
		s.next()
		err = ParseTypeDefs(s)
	case TOK_BREAK:
		s.next()
		err = ParseBreak(s)
	case TOK_FAIL:
		s.next()
		err = ParseFail(s)
	case TOK_CONTINUE:
		s.next()
		err = ParseContinue(s)
	case TOK_FOR:
		s.next()
		err = ParseFor(s)
	case TOK_LOOP:
		s.next()
		err = ParseLoop(s)
	case TOK_APPEND:
		s.next()
		err = ParseAppend(s)
	case TOK_SYSCALL:
		s.next()
		err = ParseSyscall(s)
		if err != nil {
			return err
		}
		code.OutputArgCode()
	default:
		err = fmt.Errorf("unknown statement starting with %s", s.tokenString)
	}
	if s.token == TOK_ONFAIL {
		err = ParseOnFail(s)
	}

	return err
}

func ParseStatements(s *State) error {
	s.HasReturned = false
	for s.token != TOK_RBRACE && s.token != TOK_COLON {
		s.CollectNextLine()
		code.EmitLineNo(s.currentLine)
		err := ParseStatement(s)
		if err != nil {
			return err
		}
		if s.token == TOK_SEMICOLON {
			s.next()
		}
		code.SetUndef()
	}
	return nil
}
