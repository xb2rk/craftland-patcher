// Code generated from lab/cc12-oracle/spike/FCGSpikeParser.g4 by ANTLR 4.9.3. DO NOT EDIT.

package fcgspike // FCGSpikeParser
import "github.com/antlr/antlr4/runtime/Go/antlr"

// FCGSpikeParserListener is a complete listener for a parse tree produced by FCGSpikeParser.
type FCGSpikeParserListener interface {
	antlr.ParseTreeListener

	// EnterSourceExpr is called when entering the sourceExpr production.
	EnterSourceExpr(c *SourceExprContext)

	// EnterExpression is called when entering the expression production.
	EnterExpression(c *ExpressionContext)

	// EnterPrimaryExpr is called when entering the primaryExpr production.
	EnterPrimaryExpr(c *PrimaryExprContext)

	// EnterOperand is called when entering the operand production.
	EnterOperand(c *OperandContext)

	// EnterBasicLit is called when entering the basicLit production.
	EnterBasicLit(c *BasicLitContext)

	// EnterInteger is called when entering the integer production.
	EnterInteger(c *IntegerContext)

	// EnterTypeofExpr is called when entering the typeofExpr production.
	EnterTypeofExpr(c *TypeofExprContext)

	// EnterGeneral_identifier_token is called when entering the general_identifier_token production.
	EnterGeneral_identifier_token(c *General_identifier_tokenContext)

	// EnterQualifiedIdent is called when entering the qualifiedIdent production.
	EnterQualifiedIdent(c *QualifiedIdentContext)

	// EnterIndex is called when entering the index production.
	EnterIndex(c *IndexContext)

	// EnterOutVar is called when entering the outVar production.
	EnterOutVar(c *OutVarContext)

	// EnterOutVarArgExpr is called when entering the outVarArgExpr production.
	EnterOutVarArgExpr(c *OutVarArgExprContext)

	// EnterListV is called when entering the listV production.
	EnterListV(c *ListVContext)

	// EnterTupleV is called when entering the tupleV production.
	EnterTupleV(c *TupleVContext)

	// EnterMapV is called when entering the mapV production.
	EnterMapV(c *MapVContext)

	// EnterLocStrV is called when entering the locStrV production.
	EnterLocStrV(c *LocStrVContext)

	// EnterExpressionBitShiftOp is called when entering the expressionBitShiftOp production.
	EnterExpressionBitShiftOp(c *ExpressionBitShiftOpContext)

	// EnterDomainType is called when entering the domainType production.
	EnterDomainType(c *DomainTypeContext)

	// EnterType_ is called when entering the type_ production.
	EnterType_(c *Type_Context)

	// ExitSourceExpr is called when exiting the sourceExpr production.
	ExitSourceExpr(c *SourceExprContext)

	// ExitExpression is called when exiting the expression production.
	ExitExpression(c *ExpressionContext)

	// ExitPrimaryExpr is called when exiting the primaryExpr production.
	ExitPrimaryExpr(c *PrimaryExprContext)

	// ExitOperand is called when exiting the operand production.
	ExitOperand(c *OperandContext)

	// ExitBasicLit is called when exiting the basicLit production.
	ExitBasicLit(c *BasicLitContext)

	// ExitInteger is called when exiting the integer production.
	ExitInteger(c *IntegerContext)

	// ExitTypeofExpr is called when exiting the typeofExpr production.
	ExitTypeofExpr(c *TypeofExprContext)

	// ExitGeneral_identifier_token is called when exiting the general_identifier_token production.
	ExitGeneral_identifier_token(c *General_identifier_tokenContext)

	// ExitQualifiedIdent is called when exiting the qualifiedIdent production.
	ExitQualifiedIdent(c *QualifiedIdentContext)

	// ExitIndex is called when exiting the index production.
	ExitIndex(c *IndexContext)

	// ExitOutVar is called when exiting the outVar production.
	ExitOutVar(c *OutVarContext)

	// ExitOutVarArgExpr is called when exiting the outVarArgExpr production.
	ExitOutVarArgExpr(c *OutVarArgExprContext)

	// ExitListV is called when exiting the listV production.
	ExitListV(c *ListVContext)

	// ExitTupleV is called when exiting the tupleV production.
	ExitTupleV(c *TupleVContext)

	// ExitMapV is called when exiting the mapV production.
	ExitMapV(c *MapVContext)

	// ExitLocStrV is called when exiting the locStrV production.
	ExitLocStrV(c *LocStrVContext)

	// ExitExpressionBitShiftOp is called when exiting the expressionBitShiftOp production.
	ExitExpressionBitShiftOp(c *ExpressionBitShiftOpContext)

	// ExitDomainType is called when exiting the domainType production.
	ExitDomainType(c *DomainTypeContext)

	// ExitType_ is called when exiting the type_ production.
	ExitType_(c *Type_Context)
}
