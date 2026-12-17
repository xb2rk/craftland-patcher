module craftland/lab/cc12-oracle/full

go 1.27.5

require github.com/antlr/antlr4/runtime/Go/antlr v1.4.10

replace github.com/antlr/antlr4/runtime/Go/antlr => ../spike/third_party/antlr

require craftland v0.0.0

replace craftland => ../../..
