// Code generated from lab/cc12-oracle/spike/FCGSpikeParser.g4 by ANTLR 4.9.3. DO NOT EDIT.

package fcgspike // FCGSpikeParser
import "github.com/antlr/antlr4/runtime/Go/antlr"

// BaseFCGSpikeParserListener is a complete listener for a parse tree produced by FCGSpikeParser.
type BaseFCGSpikeParserListener struct{}

var _ FCGSpikeParserListener = &BaseFCGSpikeParserListener{}

// VisitTerminal is called when a terminal node is visited.
func (s *BaseFCGSpikeParserListener) VisitTerminal(node antlr.TerminalNode) {}

// VisitErrorNode is called when an error node is visited.
func (s *BaseFCGSpikeParserListener) VisitErrorNode(node antlr.ErrorNode) {}

// EnterEveryRule is called when any rule is entered.
func (s *BaseFCGSpikeParserListener) EnterEveryRule(ctx antlr.ParserRuleContext) {}

// ExitEveryRule is called when any rule is exited.
func (s *BaseFCGSpikeParserListener) ExitEveryRule(ctx antlr.ParserRuleContext) {}

// EnterSourceExpr is called when production sourceExpr is entered.
func (s *BaseFCGSpikeParserListener) EnterSourceExpr(ctx *SourceExprContext) {}

// ExitSourceExpr is called when production sourceExpr is exited.
func (s *BaseFCGSpikeParserListener) ExitSourceExpr(ctx *SourceExprContext) {}

// EnterExpression is called when production expression is entered.
func (s *BaseFCGSpikeParserListener) EnterExpression(ctx *ExpressionContext) {}

// ExitExpression is called when production expression is exited.
func (s *BaseFCGSpikeParserListener) ExitExpression(ctx *ExpressionContext) {}

// EnterPrimaryExpr is called when production primaryExpr is entered.
func (s *BaseFCGSpikeParserListener) EnterPrimaryExpr(ctx *PrimaryExprContext) {}

// ExitPrimaryExpr is called when production primaryExpr is exited.
func (s *BaseFCGSpikeParserListener) ExitPrimaryExpr(ctx *PrimaryExprContext) {}

// EnterOperand is called when production operand is entered.
func (s *BaseFCGSpikeParserListener) EnterOperand(ctx *OperandContext) {}

// ExitOperand is called when production operand is exited.
func (s *BaseFCGSpikeParserListener) ExitOperand(ctx *OperandContext) {}

// EnterBasicLit is called when production basicLit is entered.
func (s *BaseFCGSpikeParserListener) EnterBasicLit(ctx *BasicLitContext) {}

// ExitBasicLit is called when production basicLit is exited.
func (s *BaseFCGSpikeParserListener) ExitBasicLit(ctx *BasicLitContext) {}

// EnterInteger is called when production integer is entered.
func (s *BaseFCGSpikeParserListener) EnterInteger(ctx *IntegerContext) {}

// ExitInteger is called when production integer is exited.
func (s *BaseFCGSpikeParserListener) ExitInteger(ctx *IntegerContext) {}

// EnterTypeofExpr is called when production typeofExpr is entered.
func (s *BaseFCGSpikeParserListener) EnterTypeofExpr(ctx *TypeofExprContext) {}

// ExitTypeofExpr is called when production typeofExpr is exited.
func (s *BaseFCGSpikeParserListener) ExitTypeofExpr(ctx *TypeofExprContext) {}

// EnterGeneral_identifier_token is called when production general_identifier_token is entered.
func (s *BaseFCGSpikeParserListener) EnterGeneral_identifier_token(ctx *General_identifier_tokenContext) {
}

// ExitGeneral_identifier_token is called when production general_identifier_token is exited.
func (s *BaseFCGSpikeParserListener) ExitGeneral_identifier_token(ctx *General_identifier_tokenContext) {
}

// EnterQualifiedIdent is called when production qualifiedIdent is entered.
func (s *BaseFCGSpikeParserListener) EnterQualifiedIdent(ctx *QualifiedIdentContext) {}

// ExitQualifiedIdent is called when production qualifiedIdent is exited.
func (s *BaseFCGSpikeParserListener) ExitQualifiedIdent(ctx *QualifiedIdentContext) {}

// EnterIndex is called when production index is entered.
func (s *BaseFCGSpikeParserListener) EnterIndex(ctx *IndexContext) {}

// ExitIndex is called when production index is exited.
func (s *BaseFCGSpikeParserListener) ExitIndex(ctx *IndexContext) {}

// EnterOutVar is called when production outVar is entered.
func (s *BaseFCGSpikeParserListener) EnterOutVar(ctx *OutVarContext) {}

// ExitOutVar is called when production outVar is exited.
func (s *BaseFCGSpikeParserListener) ExitOutVar(ctx *OutVarContext) {}

// EnterOutVarArgExpr is called when production outVarArgExpr is entered.
func (s *BaseFCGSpikeParserListener) EnterOutVarArgExpr(ctx *OutVarArgExprContext) {}

// ExitOutVarArgExpr is called when production outVarArgExpr is exited.
func (s *BaseFCGSpikeParserListener) ExitOutVarArgExpr(ctx *OutVarArgExprContext) {}

// EnterListV is called when production listV is entered.
func (s *BaseFCGSpikeParserListener) EnterListV(ctx *ListVContext) {}

// ExitListV is called when production listV is exited.
func (s *BaseFCGSpikeParserListener) ExitListV(ctx *ListVContext) {}

// EnterTupleV is called when production tupleV is entered.
func (s *BaseFCGSpikeParserListener) EnterTupleV(ctx *TupleVContext) {}

// ExitTupleV is called when production tupleV is exited.
func (s *BaseFCGSpikeParserListener) ExitTupleV(ctx *TupleVContext) {}

// EnterMapV is called when production mapV is entered.
func (s *BaseFCGSpikeParserListener) EnterMapV(ctx *MapVContext) {}

// ExitMapV is called when production mapV is exited.
func (s *BaseFCGSpikeParserListener) ExitMapV(ctx *MapVContext) {}

// EnterLocStrV is called when production locStrV is entered.
func (s *BaseFCGSpikeParserListener) EnterLocStrV(ctx *LocStrVContext) {}

// ExitLocStrV is called when production locStrV is exited.
func (s *BaseFCGSpikeParserListener) ExitLocStrV(ctx *LocStrVContext) {}

// EnterExpressionBitShiftOp is called when production expressionBitShiftOp is entered.
func (s *BaseFCGSpikeParserListener) EnterExpressionBitShiftOp(ctx *ExpressionBitShiftOpContext) {}

// ExitExpressionBitShiftOp is called when production expressionBitShiftOp is exited.
func (s *BaseFCGSpikeParserListener) ExitExpressionBitShiftOp(ctx *ExpressionBitShiftOpContext) {}

// EnterDomainType is called when production domainType is entered.
func (s *BaseFCGSpikeParserListener) EnterDomainType(ctx *DomainTypeContext) {}

// ExitDomainType is called when production domainType is exited.
func (s *BaseFCGSpikeParserListener) ExitDomainType(ctx *DomainTypeContext) {}

// EnterType_ is called when production type_ is entered.
func (s *BaseFCGSpikeParserListener) EnterType_(ctx *Type_Context) {}

// ExitType_ is called when production type_ is exited.
func (s *BaseFCGSpikeParserListener) ExitType_(ctx *Type_Context) {}
