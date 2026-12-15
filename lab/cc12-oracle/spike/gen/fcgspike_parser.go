// Code generated from lab/cc12-oracle/spike/FCGSpikeParser.g4 by ANTLR 4.9.3. DO NOT EDIT.

package fcgspike // FCGSpikeParser
import (
	"fmt"
	"reflect"
	"strconv"

	"github.com/antlr/antlr4/runtime/Go/antlr"
)

// Suppress unused import errors
var _ = fmt.Printf
var _ = reflect.Copy
var _ = strconv.Itoa

var parserATN = []uint16{
	3, 24715, 42794, 33075, 47597, 16764, 15335, 30598, 22884, 3, 131, 281,
	4, 2, 9, 2, 4, 3, 9, 3, 4, 4, 9, 4, 4, 5, 9, 5, 4, 6, 9, 6, 4, 7, 9, 7,
	4, 8, 9, 8, 4, 9, 9, 9, 4, 10, 9, 10, 4, 11, 9, 11, 4, 12, 9, 12, 4, 13,
	9, 13, 4, 14, 9, 14, 4, 15, 9, 15, 4, 16, 9, 16, 4, 17, 9, 17, 4, 18, 9,
	18, 4, 19, 9, 19, 3, 2, 3, 2, 3, 2, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 7, 3, 51, 10, 3, 12, 3, 14, 3, 54, 11, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 5, 3, 61, 10, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 7, 3, 99, 10, 3, 12, 3, 14, 3, 102,
	11, 3, 5, 3, 104, 10, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 7, 3, 117, 10, 3, 12, 3, 14, 3, 120, 11, 3, 3, 3, 3,
	3, 7, 3, 124, 10, 3, 12, 3, 14, 3, 127, 11, 3, 3, 4, 3, 4, 3, 5, 3, 5,
	3, 5, 3, 5, 3, 5, 3, 5, 3, 5, 3, 5, 3, 5, 5, 5, 140, 10, 5, 3, 6, 3, 6,
	3, 6, 3, 6, 3, 6, 3, 6, 3, 6, 3, 6, 3, 6, 3, 6, 3, 6, 3, 6, 3, 6, 3, 6,
	3, 6, 3, 6, 3, 6, 5, 6, 159, 10, 6, 3, 7, 5, 7, 162, 10, 7, 3, 7, 3, 7,
	3, 8, 3, 8, 3, 8, 3, 8, 3, 8, 3, 9, 3, 9, 3, 10, 3, 10, 3, 11, 3, 11, 3,
	11, 3, 11, 3, 12, 3, 12, 3, 12, 3, 13, 3, 13, 3, 13, 3, 13, 3, 13, 5, 13,
	187, 10, 13, 3, 13, 3, 13, 3, 13, 3, 13, 7, 13, 193, 10, 13, 12, 13, 14,
	13, 196, 11, 13, 5, 13, 198, 10, 13, 3, 13, 3, 13, 3, 14, 3, 14, 3, 14,
	3, 14, 7, 14, 206, 10, 14, 12, 14, 14, 14, 209, 11, 14, 5, 14, 211, 10,
	14, 3, 14, 3, 14, 3, 15, 3, 15, 3, 15, 3, 15, 3, 15, 3, 15, 3, 15, 3, 15,
	3, 15, 7, 15, 224, 10, 15, 12, 15, 14, 15, 227, 11, 15, 5, 15, 229, 10,
	15, 3, 15, 3, 15, 3, 16, 3, 16, 3, 16, 3, 16, 3, 16, 3, 17, 3, 17, 3, 17,
	3, 17, 5, 17, 242, 10, 17, 3, 18, 3, 18, 3, 18, 5, 18, 247, 10, 18, 3,
	18, 3, 18, 3, 19, 3, 19, 3, 19, 3, 19, 3, 19, 7, 19, 256, 10, 19, 12, 19,
	14, 19, 259, 11, 19, 3, 19, 3, 19, 5, 19, 263, 10, 19, 3, 19, 3, 19, 3,
	19, 3, 19, 3, 19, 7, 19, 270, 10, 19, 12, 19, 14, 19, 273, 11, 19, 3, 19,
	3, 19, 5, 19, 277, 10, 19, 5, 19, 279, 10, 19, 3, 19, 2, 3, 4, 20, 2, 4,
	6, 8, 10, 12, 14, 16, 18, 20, 22, 24, 26, 28, 30, 32, 34, 36, 2, 10, 3,
	2, 101, 104, 4, 2, 97, 98, 105, 105, 3, 2, 103, 104, 3, 2, 79, 84, 3, 2,
	106, 109, 9, 2, 17, 17, 19, 19, 45, 45, 51, 51, 55, 56, 58, 58, 62, 62,
	4, 2, 62, 62, 122, 122, 3, 2, 44, 58, 2, 322, 2, 38, 3, 2, 2, 2, 4, 60,
	3, 2, 2, 2, 6, 128, 3, 2, 2, 2, 8, 139, 3, 2, 2, 2, 10, 158, 3, 2, 2, 2,
	12, 161, 3, 2, 2, 2, 14, 165, 3, 2, 2, 2, 16, 170, 3, 2, 2, 2, 18, 172,
	3, 2, 2, 2, 20, 174, 3, 2, 2, 2, 22, 178, 3, 2, 2, 2, 24, 186, 3, 2, 2,
	2, 26, 201, 3, 2, 2, 2, 28, 214, 3, 2, 2, 2, 30, 232, 3, 2, 2, 2, 32, 241,
	3, 2, 2, 2, 34, 246, 3, 2, 2, 2, 36, 278, 3, 2, 2, 2, 38, 39, 5, 4, 3,
	2, 39, 40, 7, 2, 2, 3, 40, 3, 3, 2, 2, 2, 41, 42, 8, 3, 1, 2, 42, 43, 7,
	63, 2, 2, 43, 44, 5, 4, 3, 2, 44, 45, 7, 64, 2, 2, 45, 61, 3, 2, 2, 2,
	46, 47, 7, 63, 2, 2, 47, 52, 5, 22, 12, 2, 48, 49, 7, 69, 2, 2, 49, 51,
	5, 22, 12, 2, 50, 48, 3, 2, 2, 2, 51, 54, 3, 2, 2, 2, 52, 50, 3, 2, 2,
	2, 52, 53, 3, 2, 2, 2, 53, 55, 3, 2, 2, 2, 54, 52, 3, 2, 2, 2, 55, 56,
	7, 64, 2, 2, 56, 61, 3, 2, 2, 2, 57, 61, 5, 6, 4, 2, 58, 59, 9, 2, 2, 2,
	59, 61, 5, 4, 3, 17, 60, 41, 3, 2, 2, 2, 60, 46, 3, 2, 2, 2, 60, 57, 3,
	2, 2, 2, 60, 58, 3, 2, 2, 2, 61, 125, 3, 2, 2, 2, 62, 63, 12, 11, 2, 2,
	63, 64, 9, 3, 2, 2, 64, 124, 5, 4, 3, 12, 65, 66, 12, 10, 2, 2, 66, 67,
	9, 4, 2, 2, 67, 124, 5, 4, 3, 11, 68, 69, 12, 9, 2, 2, 69, 70, 5, 32, 17,
	2, 70, 71, 5, 4, 3, 10, 71, 124, 3, 2, 2, 2, 72, 73, 12, 8, 2, 2, 73, 74,
	7, 99, 2, 2, 74, 124, 5, 4, 3, 9, 75, 76, 12, 7, 2, 2, 76, 77, 7, 100,
	2, 2, 77, 124, 5, 4, 3, 8, 78, 79, 12, 6, 2, 2, 79, 80, 7, 96, 2, 2, 80,
	124, 5, 4, 3, 7, 81, 82, 12, 5, 2, 2, 82, 83, 9, 5, 2, 2, 83, 124, 5, 4,
	3, 6, 84, 85, 12, 4, 2, 2, 85, 86, 7, 78, 2, 2, 86, 124, 5, 4, 3, 5, 87,
	88, 12, 3, 2, 2, 88, 89, 7, 77, 2, 2, 89, 124, 5, 4, 3, 4, 90, 91, 12,
	16, 2, 2, 91, 92, 7, 39, 2, 2, 92, 124, 5, 34, 18, 2, 93, 94, 12, 15, 2,
	2, 94, 103, 7, 63, 2, 2, 95, 100, 5, 4, 3, 2, 96, 97, 7, 69, 2, 2, 97,
	99, 5, 4, 3, 2, 98, 96, 3, 2, 2, 2, 99, 102, 3, 2, 2, 2, 100, 98, 3, 2,
	2, 2, 100, 101, 3, 2, 2, 2, 101, 104, 3, 2, 2, 2, 102, 100, 3, 2, 2, 2,
	103, 95, 3, 2, 2, 2, 103, 104, 3, 2, 2, 2, 104, 105, 3, 2, 2, 2, 105, 124,
	7, 64, 2, 2, 106, 107, 12, 14, 2, 2, 107, 108, 7, 72, 2, 2, 108, 124, 5,
	18, 10, 2, 109, 110, 12, 13, 2, 2, 110, 124, 5, 20, 11, 2, 111, 112, 12,
	12, 2, 2, 112, 113, 7, 81, 2, 2, 113, 118, 5, 34, 18, 2, 114, 115, 7, 69,
	2, 2, 115, 117, 5, 34, 18, 2, 116, 114, 3, 2, 2, 2, 117, 120, 3, 2, 2,
	2, 118, 116, 3, 2, 2, 2, 118, 119, 3, 2, 2, 2, 119, 121, 3, 2, 2, 2, 120,
	118, 3, 2, 2, 2, 121, 122, 7, 83, 2, 2, 122, 124, 3, 2, 2, 2, 123, 62,
	3, 2, 2, 2, 123, 65, 3, 2, 2, 2, 123, 68, 3, 2, 2, 2, 123, 72, 3, 2, 2,
	2, 123, 75, 3, 2, 2, 2, 123, 78, 3, 2, 2, 2, 123, 81, 3, 2, 2, 2, 123,
	84, 3, 2, 2, 2, 123, 87, 3, 2, 2, 2, 123, 90, 3, 2, 2, 2, 123, 93, 3, 2,
	2, 2, 123, 106, 3, 2, 2, 2, 123, 109, 3, 2, 2, 2, 123, 111, 3, 2, 2, 2,
	124, 127, 3, 2, 2, 2, 125, 123, 3, 2, 2, 2, 125, 126, 3, 2, 2, 2, 126,
	5, 3, 2, 2, 2, 127, 125, 3, 2, 2, 2, 128, 129, 5, 8, 5, 2, 129, 7, 3, 2,
	2, 2, 130, 140, 5, 10, 6, 2, 131, 140, 7, 40, 2, 2, 132, 140, 7, 41, 2,
	2, 133, 140, 5, 24, 13, 2, 134, 140, 5, 26, 14, 2, 135, 140, 5, 28, 15,
	2, 136, 140, 5, 30, 16, 2, 137, 140, 5, 18, 10, 2, 138, 140, 5, 14, 8,
	2, 139, 130, 3, 2, 2, 2, 139, 131, 3, 2, 2, 2, 139, 132, 3, 2, 2, 2, 139,
	133, 3, 2, 2, 2, 139, 134, 3, 2, 2, 2, 139, 135, 3, 2, 2, 2, 139, 136,
	3, 2, 2, 2, 139, 137, 3, 2, 2, 2, 139, 138, 3, 2, 2, 2, 140, 9, 3, 2, 2,
	2, 141, 159, 5, 12, 7, 2, 142, 159, 7, 110, 2, 2, 143, 159, 7, 111, 2,
	2, 144, 159, 7, 112, 2, 2, 145, 159, 7, 113, 2, 2, 146, 159, 7, 114, 2,
	2, 147, 159, 7, 115, 2, 2, 148, 159, 7, 116, 2, 2, 149, 159, 7, 117, 2,
	2, 150, 159, 7, 118, 2, 2, 151, 159, 7, 119, 2, 2, 152, 159, 7, 120, 2,
	2, 153, 159, 7, 121, 2, 2, 154, 159, 7, 122, 2, 2, 155, 159, 7, 59, 2,
	2, 156, 159, 7, 60, 2, 2, 157, 159, 7, 61, 2, 2, 158, 141, 3, 2, 2, 2,
	158, 142, 3, 2, 2, 2, 158, 143, 3, 2, 2, 2, 158, 144, 3, 2, 2, 2, 158,
	145, 3, 2, 2, 2, 158, 146, 3, 2, 2, 2, 158, 147, 3, 2, 2, 2, 158, 148,
	3, 2, 2, 2, 158, 149, 3, 2, 2, 2, 158, 150, 3, 2, 2, 2, 158, 151, 3, 2,
	2, 2, 158, 152, 3, 2, 2, 2, 158, 153, 3, 2, 2, 2, 158, 154, 3, 2, 2, 2,
	158, 155, 3, 2, 2, 2, 158, 156, 3, 2, 2, 2, 158, 157, 3, 2, 2, 2, 159,
	11, 3, 2, 2, 2, 160, 162, 7, 104, 2, 2, 161, 160, 3, 2, 2, 2, 161, 162,
	3, 2, 2, 2, 162, 163, 3, 2, 2, 2, 163, 164, 9, 6, 2, 2, 164, 13, 3, 2,
	2, 2, 165, 166, 7, 43, 2, 2, 166, 167, 7, 63, 2, 2, 167, 168, 5, 34, 18,
	2, 168, 169, 7, 64, 2, 2, 169, 15, 3, 2, 2, 2, 170, 171, 9, 7, 2, 2, 171,
	17, 3, 2, 2, 2, 172, 173, 5, 16, 9, 2, 173, 19, 3, 2, 2, 2, 174, 175, 7,
	67, 2, 2, 175, 176, 5, 4, 3, 2, 176, 177, 7, 68, 2, 2, 177, 21, 3, 2, 2,
	2, 178, 179, 7, 42, 2, 2, 179, 180, 5, 18, 10, 2, 180, 23, 3, 2, 2, 2,
	181, 182, 7, 55, 2, 2, 182, 183, 7, 81, 2, 2, 183, 184, 5, 34, 18, 2, 184,
	185, 7, 83, 2, 2, 185, 187, 3, 2, 2, 2, 186, 181, 3, 2, 2, 2, 186, 187,
	3, 2, 2, 2, 187, 188, 3, 2, 2, 2, 188, 197, 7, 65, 2, 2, 189, 194, 5, 4,
	3, 2, 190, 191, 7, 69, 2, 2, 191, 193, 5, 4, 3, 2, 192, 190, 3, 2, 2, 2,
	193, 196, 3, 2, 2, 2, 194, 192, 3, 2, 2, 2, 194, 195, 3, 2, 2, 2, 195,
	198, 3, 2, 2, 2, 196, 194, 3, 2, 2, 2, 197, 189, 3, 2, 2, 2, 197, 198,
	3, 2, 2, 2, 198, 199, 3, 2, 2, 2, 199, 200, 7, 66, 2, 2, 200, 25, 3, 2,
	2, 2, 201, 210, 7, 63, 2, 2, 202, 207, 5, 4, 3, 2, 203, 204, 7, 69, 2,
	2, 204, 206, 5, 4, 3, 2, 205, 203, 3, 2, 2, 2, 206, 209, 3, 2, 2, 2, 207,
	205, 3, 2, 2, 2, 207, 208, 3, 2, 2, 2, 208, 211, 3, 2, 2, 2, 209, 207,
	3, 2, 2, 2, 210, 202, 3, 2, 2, 2, 210, 211, 3, 2, 2, 2, 211, 212, 3, 2,
	2, 2, 212, 213, 7, 64, 2, 2, 213, 27, 3, 2, 2, 2, 214, 228, 7, 65, 2, 2,
	215, 216, 5, 4, 3, 2, 216, 217, 7, 71, 2, 2, 217, 225, 5, 4, 3, 2, 218,
	219, 7, 69, 2, 2, 219, 220, 5, 4, 3, 2, 220, 221, 7, 71, 2, 2, 221, 222,
	5, 4, 3, 2, 222, 224, 3, 2, 2, 2, 223, 218, 3, 2, 2, 2, 224, 227, 3, 2,
	2, 2, 225, 223, 3, 2, 2, 2, 225, 226, 3, 2, 2, 2, 226, 229, 3, 2, 2, 2,
	227, 225, 3, 2, 2, 2, 228, 215, 3, 2, 2, 2, 228, 229, 3, 2, 2, 2, 229,
	230, 3, 2, 2, 2, 230, 231, 7, 66, 2, 2, 231, 29, 3, 2, 2, 2, 232, 233,
	7, 57, 2, 2, 233, 234, 7, 63, 2, 2, 234, 235, 9, 8, 2, 2, 235, 236, 7,
	64, 2, 2, 236, 31, 3, 2, 2, 2, 237, 238, 7, 81, 2, 2, 238, 242, 7, 81,
	2, 2, 239, 240, 7, 83, 2, 2, 240, 242, 7, 83, 2, 2, 241, 237, 3, 2, 2,
	2, 241, 239, 3, 2, 2, 2, 242, 33, 3, 2, 2, 2, 243, 244, 5, 18, 10, 2, 244,
	245, 7, 72, 2, 2, 245, 247, 3, 2, 2, 2, 246, 243, 3, 2, 2, 2, 246, 247,
	3, 2, 2, 2, 247, 248, 3, 2, 2, 2, 248, 249, 5, 36, 19, 2, 249, 35, 3, 2,
	2, 2, 250, 262, 9, 9, 2, 2, 251, 252, 7, 81, 2, 2, 252, 257, 5, 34, 18,
	2, 253, 254, 7, 69, 2, 2, 254, 256, 5, 34, 18, 2, 255, 253, 3, 2, 2, 2,
	256, 259, 3, 2, 2, 2, 257, 255, 3, 2, 2, 2, 257, 258, 3, 2, 2, 2, 258,
	260, 3, 2, 2, 2, 259, 257, 3, 2, 2, 2, 260, 261, 7, 83, 2, 2, 261, 263,
	3, 2, 2, 2, 262, 251, 3, 2, 2, 2, 262, 263, 3, 2, 2, 2, 263, 279, 3, 2,
	2, 2, 264, 276, 5, 18, 10, 2, 265, 266, 7, 81, 2, 2, 266, 271, 5, 34, 18,
	2, 267, 268, 7, 69, 2, 2, 268, 270, 5, 34, 18, 2, 269, 267, 3, 2, 2, 2,
	270, 273, 3, 2, 2, 2, 271, 269, 3, 2, 2, 2, 271, 272, 3, 2, 2, 2, 272,
	274, 3, 2, 2, 2, 273, 271, 3, 2, 2, 2, 274, 275, 7, 83, 2, 2, 275, 277,
	3, 2, 2, 2, 276, 265, 3, 2, 2, 2, 276, 277, 3, 2, 2, 2, 277, 279, 3, 2,
	2, 2, 278, 250, 3, 2, 2, 2, 278, 264, 3, 2, 2, 2, 279, 37, 3, 2, 2, 2,
	26, 52, 60, 100, 103, 118, 123, 125, 139, 158, 161, 186, 194, 197, 207,
	210, 225, 228, 241, 246, 257, 262, 271, 276, 278,
}
var literalNames = []string{
	"", "'define'", "'alias'", "'enum'", "'tuple'", "'abstract'", "'component'",
	"'struct'", "'export'", "'partial'", "'readonly'", "'accept'", "'bridging'",
	"'combine'", "'declare'", "'element'", "'import'", "'from'", "'static'",
	"'graph'", "'bind'", "'event'", "'func'", "'start'", "'wait'", "'async'",
	"'if'", "'else'", "'for'", "'in'", "'while'", "'break'", "'continue'",
	"'return'", "'switch'", "'case'", "'var'", "'as'", "'thisEntity'", "'globalEntity'",
	"'out'", "'typeof'", "'object'", "'Type'", "'bool'", "'int'", "'int64'",
	"'float'", "'string'", "'Color'", "'Vector2'", "'Vector3'", "'Quaternion'",
	"'List'", "'Map'", "'LocString'", "'entity'", "'true'", "'false'", "'nil'",
	"", "'('", "')'", "'{'", "'}'", "'['", "']'", "','", "';'", "':'", "'.'",
	"'++'", "'--'", "':='", "'#'", "'||'", "'&&'", "'=='", "'!='", "'<'", "'<='",
	"'>'", "'>='", "'='", "'+='", "'-='", "'*='", "'/='", "'%='", "'&='", "'^='",
	"'|='", "'>>='", "'<<='", "'|'", "'/'", "'%'", "'&'", "'^'", "'!'", "'~'",
	"'+'", "'-'", "'*'",
}
var symbolicNames = []string{
	"", "DEFINE", "ALIAS", "ENUM", "TUPLE", "ABSTRACT", "COMPONENT", "STRUCT",
	"EXPORT", "PARTIAL", "READONLY", "ACCEPT", "BRIDGING", "COMBINE", "DECLARE",
	"ELEMENT", "IMPORT", "FROM", "STATIC", "GRAPH", "BIND", "EVENT", "FUNC",
	"START", "WAIT", "ASYNC", "IF", "ELSE", "FOR", "IN", "WHILE", "BREAK",
	"CONTINUE", "RETURN", "SWITCH", "CASE", "VAR", "AS", "THISENTITY", "GLOBALENTITY",
	"OUT", "TYPEOF", "OBJECT", "TYPE", "BOOL", "INT", "INT64", "FLOAT", "STRING",
	"COLOR", "VECTOR2", "VECTOR3", "QUATERNION", "LIST", "MAP", "LOC_STRING",
	"ENTITY", "TRUE", "FALSE", "NIL_LIT", "IDENTIFIER", "L_PAREN", "R_PAREN",
	"L_CURLY", "R_CURLY", "L_BRACKET", "R_BRACKET", "COMMA", "SEMI", "COLON",
	"DOT", "PLUS_PLUS", "MINUS_MINUS", "DECLARE_ASSIGN", "HASHTAG", "LOGICAL_OR",
	"LOGICAL_AND", "EQUALS", "NOT_EQUALS", "LESS", "LESS_OR_EQUALS", "GREATER",
	"GREATER_OR_EQUALS", "ASSIGN", "PLUS_ASSIGN", "MINUS_ASSIGN", "STAR_ASSIGN",
	"DIV_ASSIGN", "MOD_ASSIGN", "AND_ASSIGN", "XOR_ASSIGN", "OR_ASSIGN", "RSHIFT_ASSIGN",
	"LSHIFT_ASSIGN", "OR", "DIV", "MOD", "AND", "XOR", "EXCLAMATION", "BIT_NOT",
	"PLUS", "MINUS", "STAR", "DECIMAL_LIT", "BINARY_LIT", "OCTAL_LIT", "HEX_LIT",
	"COLOR_HEX_LIT", "FLOAT_LIT", "DECIMAL_FLOAT_LIT", "HEX_FLOAT_LIT", "IMAGINARY_LIT",
	"RUNE_LIT", "BYTE_VALUE", "OCTAL_BYTE_VALUE", "HEX_BYTE_VALUE", "LITTLE_U_VALUE",
	"BIG_U_VALUE", "RAW_STRING_LIT", "INTERPRETED_STRING_LIT", "WS", "COMMENT",
	"TERMINATOR", "LINE_COMMENT", "WS_NLSEMI", "COMMENT_NLSEMI", "LINE_COMMENT_NLSEMI",
	"EOS", "OTHER",
}

var ruleNames = []string{
	"sourceExpr", "expression", "primaryExpr", "operand", "basicLit", "integer",
	"typeofExpr", "general_identifier_token", "qualifiedIdent", "index", "outVarArgExpr",
	"listV", "tupleV", "mapV", "locStrV", "expressionBitShiftOp", "domainType",
	"type_",
}

type FCGSpikeParser struct {
	*antlr.BaseParser
}

// NewFCGSpikeParser produces a new parser instance for the optional input antlr.TokenStream.
//
// The *FCGSpikeParser instance produced may be reused by calling the SetInputStream method.
// The initial parser configuration is expensive to construct, and the object is not thread-safe;
// however, if used within a Golang sync.Pool, the construction cost amortizes well and the
// objects can be used in a thread-safe manner.
func NewFCGSpikeParser(input antlr.TokenStream) *FCGSpikeParser {
	this := new(FCGSpikeParser)
	deserializer := antlr.NewATNDeserializer(nil)
	deserializedATN := deserializer.DeserializeFromUInt16(parserATN)
	decisionToDFA := make([]*antlr.DFA, len(deserializedATN.DecisionToState))
	for index, ds := range deserializedATN.DecisionToState {
		decisionToDFA[index] = antlr.NewDFA(ds, index)
	}
	this.BaseParser = antlr.NewBaseParser(input)

	this.Interpreter = antlr.NewParserATNSimulator(this, deserializedATN, decisionToDFA, antlr.NewPredictionContextCache())
	this.RuleNames = ruleNames
	this.LiteralNames = literalNames
	this.SymbolicNames = symbolicNames
	this.GrammarFileName = "FCGSpikeParser.g4"

	return this
}

// FCGSpikeParser tokens.
const (
	FCGSpikeParserEOF                    = antlr.TokenEOF
	FCGSpikeParserDEFINE                 = 1
	FCGSpikeParserALIAS                  = 2
	FCGSpikeParserENUM                   = 3
	FCGSpikeParserTUPLE                  = 4
	FCGSpikeParserABSTRACT               = 5
	FCGSpikeParserCOMPONENT              = 6
	FCGSpikeParserSTRUCT                 = 7
	FCGSpikeParserEXPORT                 = 8
	FCGSpikeParserPARTIAL                = 9
	FCGSpikeParserREADONLY               = 10
	FCGSpikeParserACCEPT                 = 11
	FCGSpikeParserBRIDGING               = 12
	FCGSpikeParserCOMBINE                = 13
	FCGSpikeParserDECLARE                = 14
	FCGSpikeParserELEMENT                = 15
	FCGSpikeParserIMPORT                 = 16
	FCGSpikeParserFROM                   = 17
	FCGSpikeParserSTATIC                 = 18
	FCGSpikeParserGRAPH                  = 19
	FCGSpikeParserBIND                   = 20
	FCGSpikeParserEVENT                  = 21
	FCGSpikeParserFUNC                   = 22
	FCGSpikeParserSTART                  = 23
	FCGSpikeParserWAIT                   = 24
	FCGSpikeParserASYNC                  = 25
	FCGSpikeParserIF                     = 26
	FCGSpikeParserELSE                   = 27
	FCGSpikeParserFOR                    = 28
	FCGSpikeParserIN                     = 29
	FCGSpikeParserWHILE                  = 30
	FCGSpikeParserBREAK                  = 31
	FCGSpikeParserCONTINUE               = 32
	FCGSpikeParserRETURN                 = 33
	FCGSpikeParserSWITCH                 = 34
	FCGSpikeParserCASE                   = 35
	FCGSpikeParserVAR                    = 36
	FCGSpikeParserAS                     = 37
	FCGSpikeParserTHISENTITY             = 38
	FCGSpikeParserGLOBALENTITY           = 39
	FCGSpikeParserOUT                    = 40
	FCGSpikeParserTYPEOF                 = 41
	FCGSpikeParserOBJECT                 = 42
	FCGSpikeParserTYPE                   = 43
	FCGSpikeParserBOOL                   = 44
	FCGSpikeParserINT                    = 45
	FCGSpikeParserINT64                  = 46
	FCGSpikeParserFLOAT                  = 47
	FCGSpikeParserSTRING                 = 48
	FCGSpikeParserCOLOR                  = 49
	FCGSpikeParserVECTOR2                = 50
	FCGSpikeParserVECTOR3                = 51
	FCGSpikeParserQUATERNION             = 52
	FCGSpikeParserLIST                   = 53
	FCGSpikeParserMAP                    = 54
	FCGSpikeParserLOC_STRING             = 55
	FCGSpikeParserENTITY                 = 56
	FCGSpikeParserTRUE                   = 57
	FCGSpikeParserFALSE                  = 58
	FCGSpikeParserNIL_LIT                = 59
	FCGSpikeParserIDENTIFIER             = 60
	FCGSpikeParserL_PAREN                = 61
	FCGSpikeParserR_PAREN                = 62
	FCGSpikeParserL_CURLY                = 63
	FCGSpikeParserR_CURLY                = 64
	FCGSpikeParserL_BRACKET              = 65
	FCGSpikeParserR_BRACKET              = 66
	FCGSpikeParserCOMMA                  = 67
	FCGSpikeParserSEMI                   = 68
	FCGSpikeParserCOLON                  = 69
	FCGSpikeParserDOT                    = 70
	FCGSpikeParserPLUS_PLUS              = 71
	FCGSpikeParserMINUS_MINUS            = 72
	FCGSpikeParserDECLARE_ASSIGN         = 73
	FCGSpikeParserHASHTAG                = 74
	FCGSpikeParserLOGICAL_OR             = 75
	FCGSpikeParserLOGICAL_AND            = 76
	FCGSpikeParserEQUALS                 = 77
	FCGSpikeParserNOT_EQUALS             = 78
	FCGSpikeParserLESS                   = 79
	FCGSpikeParserLESS_OR_EQUALS         = 80
	FCGSpikeParserGREATER                = 81
	FCGSpikeParserGREATER_OR_EQUALS      = 82
	FCGSpikeParserASSIGN                 = 83
	FCGSpikeParserPLUS_ASSIGN            = 84
	FCGSpikeParserMINUS_ASSIGN           = 85
	FCGSpikeParserSTAR_ASSIGN            = 86
	FCGSpikeParserDIV_ASSIGN             = 87
	FCGSpikeParserMOD_ASSIGN             = 88
	FCGSpikeParserAND_ASSIGN             = 89
	FCGSpikeParserXOR_ASSIGN             = 90
	FCGSpikeParserOR_ASSIGN              = 91
	FCGSpikeParserRSHIFT_ASSIGN          = 92
	FCGSpikeParserLSHIFT_ASSIGN          = 93
	FCGSpikeParserOR                     = 94
	FCGSpikeParserDIV                    = 95
	FCGSpikeParserMOD                    = 96
	FCGSpikeParserAND                    = 97
	FCGSpikeParserXOR                    = 98
	FCGSpikeParserEXCLAMATION            = 99
	FCGSpikeParserBIT_NOT                = 100
	FCGSpikeParserPLUS                   = 101
	FCGSpikeParserMINUS                  = 102
	FCGSpikeParserSTAR                   = 103
	FCGSpikeParserDECIMAL_LIT            = 104
	FCGSpikeParserBINARY_LIT             = 105
	FCGSpikeParserOCTAL_LIT              = 106
	FCGSpikeParserHEX_LIT                = 107
	FCGSpikeParserCOLOR_HEX_LIT          = 108
	FCGSpikeParserFLOAT_LIT              = 109
	FCGSpikeParserDECIMAL_FLOAT_LIT      = 110
	FCGSpikeParserHEX_FLOAT_LIT          = 111
	FCGSpikeParserIMAGINARY_LIT          = 112
	FCGSpikeParserRUNE_LIT               = 113
	FCGSpikeParserBYTE_VALUE             = 114
	FCGSpikeParserOCTAL_BYTE_VALUE       = 115
	FCGSpikeParserHEX_BYTE_VALUE         = 116
	FCGSpikeParserLITTLE_U_VALUE         = 117
	FCGSpikeParserBIG_U_VALUE            = 118
	FCGSpikeParserRAW_STRING_LIT         = 119
	FCGSpikeParserINTERPRETED_STRING_LIT = 120
	FCGSpikeParserWS                     = 121
	FCGSpikeParserCOMMENT                = 122
	FCGSpikeParserTERMINATOR             = 123
	FCGSpikeParserLINE_COMMENT           = 124
	FCGSpikeParserWS_NLSEMI              = 125
	FCGSpikeParserCOMMENT_NLSEMI         = 126
	FCGSpikeParserLINE_COMMENT_NLSEMI    = 127
	FCGSpikeParserEOS                    = 128
	FCGSpikeParserOTHER                  = 129
)

// FCGSpikeParser rules.
const (
	FCGSpikeParserRULE_sourceExpr               = 0
	FCGSpikeParserRULE_expression               = 1
	FCGSpikeParserRULE_primaryExpr              = 2
	FCGSpikeParserRULE_operand                  = 3
	FCGSpikeParserRULE_basicLit                 = 4
	FCGSpikeParserRULE_integer                  = 5
	FCGSpikeParserRULE_typeofExpr               = 6
	FCGSpikeParserRULE_general_identifier_token = 7
	FCGSpikeParserRULE_qualifiedIdent           = 8
	FCGSpikeParserRULE_index                    = 9
	FCGSpikeParserRULE_outVarArgExpr            = 10
	FCGSpikeParserRULE_listV                    = 11
	FCGSpikeParserRULE_tupleV                   = 12
	FCGSpikeParserRULE_mapV                     = 13
	FCGSpikeParserRULE_locStrV                  = 14
	FCGSpikeParserRULE_expressionBitShiftOp     = 15
	FCGSpikeParserRULE_domainType               = 16
	FCGSpikeParserRULE_type_                    = 17
)

// ISourceExprContext is an interface to support dynamic dispatch.
type ISourceExprContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsSourceExprContext differentiates from other interfaces.
	IsSourceExprContext()
}

type SourceExprContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptySourceExprContext() *SourceExprContext {
	var p = new(SourceExprContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_sourceExpr
	return p
}

func (*SourceExprContext) IsSourceExprContext() {}

func NewSourceExprContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *SourceExprContext {
	var p = new(SourceExprContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_sourceExpr

	return p
}

func (s *SourceExprContext) GetParser() antlr.Parser { return s.parser }

func (s *SourceExprContext) Expression() IExpressionContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IExpressionContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IExpressionContext)
}

func (s *SourceExprContext) EOF() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserEOF, 0)
}

func (s *SourceExprContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *SourceExprContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *SourceExprContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterSourceExpr(s)
	}
}

func (s *SourceExprContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitSourceExpr(s)
	}
}

func (p *FCGSpikeParser) SourceExpr() (localctx ISourceExprContext) {
	this := p
	_ = this

	localctx = NewSourceExprContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 0, FCGSpikeParserRULE_sourceExpr)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(36)
		p.expression(0)
	}
	{
		p.SetState(37)
		p.Match(FCGSpikeParserEOF)
	}

	return localctx
}

// IExpressionContext is an interface to support dynamic dispatch.
type IExpressionContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsExpressionContext differentiates from other interfaces.
	IsExpressionContext()
}

type ExpressionContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyExpressionContext() *ExpressionContext {
	var p = new(ExpressionContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_expression
	return p
}

func (*ExpressionContext) IsExpressionContext() {}

func NewExpressionContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *ExpressionContext {
	var p = new(ExpressionContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_expression

	return p
}

func (s *ExpressionContext) GetParser() antlr.Parser { return s.parser }

func (s *ExpressionContext) L_PAREN() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserL_PAREN, 0)
}

func (s *ExpressionContext) AllExpression() []IExpressionContext {
	var ts = s.GetTypedRuleContexts(reflect.TypeOf((*IExpressionContext)(nil)).Elem())
	var tst = make([]IExpressionContext, len(ts))

	for i, t := range ts {
		if t != nil {
			tst[i] = t.(IExpressionContext)
		}
	}

	return tst
}

func (s *ExpressionContext) Expression(i int) IExpressionContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IExpressionContext)(nil)).Elem(), i)

	if t == nil {
		return nil
	}

	return t.(IExpressionContext)
}

func (s *ExpressionContext) R_PAREN() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserR_PAREN, 0)
}

func (s *ExpressionContext) AllOutVarArgExpr() []IOutVarArgExprContext {
	var ts = s.GetTypedRuleContexts(reflect.TypeOf((*IOutVarArgExprContext)(nil)).Elem())
	var tst = make([]IOutVarArgExprContext, len(ts))

	for i, t := range ts {
		if t != nil {
			tst[i] = t.(IOutVarArgExprContext)
		}
	}

	return tst
}

func (s *ExpressionContext) OutVarArgExpr(i int) IOutVarArgExprContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IOutVarArgExprContext)(nil)).Elem(), i)

	if t == nil {
		return nil
	}

	return t.(IOutVarArgExprContext)
}

func (s *ExpressionContext) AllCOMMA() []antlr.TerminalNode {
	return s.GetTokens(FCGSpikeParserCOMMA)
}

func (s *ExpressionContext) COMMA(i int) antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOMMA, i)
}

func (s *ExpressionContext) PrimaryExpr() IPrimaryExprContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IPrimaryExprContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IPrimaryExprContext)
}

func (s *ExpressionContext) EXCLAMATION() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserEXCLAMATION, 0)
}

func (s *ExpressionContext) BIT_NOT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserBIT_NOT, 0)
}

func (s *ExpressionContext) PLUS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserPLUS, 0)
}

func (s *ExpressionContext) MINUS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserMINUS, 0)
}

func (s *ExpressionContext) STAR() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserSTAR, 0)
}

func (s *ExpressionContext) DIV() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserDIV, 0)
}

func (s *ExpressionContext) MOD() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserMOD, 0)
}

func (s *ExpressionContext) ExpressionBitShiftOp() IExpressionBitShiftOpContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IExpressionBitShiftOpContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IExpressionBitShiftOpContext)
}

func (s *ExpressionContext) AND() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserAND, 0)
}

func (s *ExpressionContext) XOR() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserXOR, 0)
}

func (s *ExpressionContext) OR() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserOR, 0)
}

func (s *ExpressionContext) EQUALS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserEQUALS, 0)
}

func (s *ExpressionContext) NOT_EQUALS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserNOT_EQUALS, 0)
}

func (s *ExpressionContext) LESS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLESS, 0)
}

func (s *ExpressionContext) LESS_OR_EQUALS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLESS_OR_EQUALS, 0)
}

func (s *ExpressionContext) GREATER() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserGREATER, 0)
}

func (s *ExpressionContext) GREATER_OR_EQUALS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserGREATER_OR_EQUALS, 0)
}

func (s *ExpressionContext) LOGICAL_AND() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLOGICAL_AND, 0)
}

func (s *ExpressionContext) LOGICAL_OR() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLOGICAL_OR, 0)
}

func (s *ExpressionContext) AS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserAS, 0)
}

func (s *ExpressionContext) AllDomainType() []IDomainTypeContext {
	var ts = s.GetTypedRuleContexts(reflect.TypeOf((*IDomainTypeContext)(nil)).Elem())
	var tst = make([]IDomainTypeContext, len(ts))

	for i, t := range ts {
		if t != nil {
			tst[i] = t.(IDomainTypeContext)
		}
	}

	return tst
}

func (s *ExpressionContext) DomainType(i int) IDomainTypeContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IDomainTypeContext)(nil)).Elem(), i)

	if t == nil {
		return nil
	}

	return t.(IDomainTypeContext)
}

func (s *ExpressionContext) DOT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserDOT, 0)
}

func (s *ExpressionContext) QualifiedIdent() IQualifiedIdentContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IQualifiedIdentContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IQualifiedIdentContext)
}

func (s *ExpressionContext) Index() IIndexContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IIndexContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IIndexContext)
}

func (s *ExpressionContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *ExpressionContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *ExpressionContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterExpression(s)
	}
}

func (s *ExpressionContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitExpression(s)
	}
}

func (p *FCGSpikeParser) Expression() (localctx IExpressionContext) {
	return p.expression(0)
}

func (p *FCGSpikeParser) expression(_p int) (localctx IExpressionContext) {
	this := p
	_ = this

	var _parentctx antlr.ParserRuleContext = p.GetParserRuleContext()
	_parentState := p.GetState()
	localctx = NewExpressionContext(p, p.GetParserRuleContext(), _parentState)
	var _prevctx IExpressionContext = localctx
	var _ antlr.ParserRuleContext = _prevctx // TODO: To prevent unused variable warning.
	_startState := 2
	p.EnterRecursionRule(localctx, 2, FCGSpikeParserRULE_expression, _p)
	var _la int

	defer func() {
		p.UnrollRecursionContexts(_parentctx)
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	var _alt int

	p.EnterOuterAlt(localctx, 1)
	p.SetState(58)
	p.GetErrorHandler().Sync(p)
	switch p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 1, p.GetParserRuleContext()) {
	case 1:
		{
			p.SetState(40)
			p.Match(FCGSpikeParserL_PAREN)
		}
		{
			p.SetState(41)
			p.expression(0)
		}
		{
			p.SetState(42)
			p.Match(FCGSpikeParserR_PAREN)
		}

	case 2:
		{
			p.SetState(44)
			p.Match(FCGSpikeParserL_PAREN)
		}
		{
			p.SetState(45)
			p.OutVarArgExpr()
		}
		p.SetState(50)
		p.GetErrorHandler().Sync(p)
		_la = p.GetTokenStream().LA(1)

		for _la == FCGSpikeParserCOMMA {
			{
				p.SetState(46)
				p.Match(FCGSpikeParserCOMMA)
			}
			{
				p.SetState(47)
				p.OutVarArgExpr()
			}

			p.SetState(52)
			p.GetErrorHandler().Sync(p)
			_la = p.GetTokenStream().LA(1)
		}
		{
			p.SetState(53)
			p.Match(FCGSpikeParserR_PAREN)
		}

	case 3:
		{
			p.SetState(55)
			p.PrimaryExpr()
		}

	case 4:
		{
			p.SetState(56)
			_la = p.GetTokenStream().LA(1)

			if !(((_la-99)&-(0x1f+1)) == 0 && ((1<<uint((_la-99)))&((1<<(FCGSpikeParserEXCLAMATION-99))|(1<<(FCGSpikeParserBIT_NOT-99))|(1<<(FCGSpikeParserPLUS-99))|(1<<(FCGSpikeParserMINUS-99)))) != 0) {
				p.GetErrorHandler().RecoverInline(p)
			} else {
				p.GetErrorHandler().ReportMatch(p)
				p.Consume()
			}
		}
		{
			p.SetState(57)
			p.expression(15)
		}

	}
	p.GetParserRuleContext().SetStop(p.GetTokenStream().LT(-1))
	p.SetState(123)
	p.GetErrorHandler().Sync(p)
	_alt = p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 6, p.GetParserRuleContext())

	for _alt != 2 && _alt != antlr.ATNInvalidAltNumber {
		if _alt == 1 {
			if p.GetParseListeners() != nil {
				p.TriggerExitRuleEvent()
			}
			_prevctx = localctx
			p.SetState(121)
			p.GetErrorHandler().Sync(p)
			switch p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 5, p.GetParserRuleContext()) {
			case 1:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(60)

				if !(p.Precpred(p.GetParserRuleContext(), 9)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 9)", ""))
				}
				{
					p.SetState(61)
					_la = p.GetTokenStream().LA(1)

					if !(((_la-95)&-(0x1f+1)) == 0 && ((1<<uint((_la-95)))&((1<<(FCGSpikeParserDIV-95))|(1<<(FCGSpikeParserMOD-95))|(1<<(FCGSpikeParserSTAR-95)))) != 0) {
						p.GetErrorHandler().RecoverInline(p)
					} else {
						p.GetErrorHandler().ReportMatch(p)
						p.Consume()
					}
				}
				{
					p.SetState(62)
					p.expression(10)
				}

			case 2:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(63)

				if !(p.Precpred(p.GetParserRuleContext(), 8)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 8)", ""))
				}
				{
					p.SetState(64)
					_la = p.GetTokenStream().LA(1)

					if !(_la == FCGSpikeParserPLUS || _la == FCGSpikeParserMINUS) {
						p.GetErrorHandler().RecoverInline(p)
					} else {
						p.GetErrorHandler().ReportMatch(p)
						p.Consume()
					}
				}
				{
					p.SetState(65)
					p.expression(9)
				}

			case 3:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(66)

				if !(p.Precpred(p.GetParserRuleContext(), 7)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 7)", ""))
				}
				{
					p.SetState(67)
					p.ExpressionBitShiftOp()
				}
				{
					p.SetState(68)
					p.expression(8)
				}

			case 4:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(70)

				if !(p.Precpred(p.GetParserRuleContext(), 6)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 6)", ""))
				}
				{
					p.SetState(71)
					p.Match(FCGSpikeParserAND)
				}
				{
					p.SetState(72)
					p.expression(7)
				}

			case 5:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(73)

				if !(p.Precpred(p.GetParserRuleContext(), 5)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 5)", ""))
				}
				{
					p.SetState(74)
					p.Match(FCGSpikeParserXOR)
				}
				{
					p.SetState(75)
					p.expression(6)
				}

			case 6:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(76)

				if !(p.Precpred(p.GetParserRuleContext(), 4)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 4)", ""))
				}
				{
					p.SetState(77)
					p.Match(FCGSpikeParserOR)
				}
				{
					p.SetState(78)
					p.expression(5)
				}

			case 7:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(79)

				if !(p.Precpred(p.GetParserRuleContext(), 3)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 3)", ""))
				}
				{
					p.SetState(80)
					_la = p.GetTokenStream().LA(1)

					if !(((_la-77)&-(0x1f+1)) == 0 && ((1<<uint((_la-77)))&((1<<(FCGSpikeParserEQUALS-77))|(1<<(FCGSpikeParserNOT_EQUALS-77))|(1<<(FCGSpikeParserLESS-77))|(1<<(FCGSpikeParserLESS_OR_EQUALS-77))|(1<<(FCGSpikeParserGREATER-77))|(1<<(FCGSpikeParserGREATER_OR_EQUALS-77)))) != 0) {
						p.GetErrorHandler().RecoverInline(p)
					} else {
						p.GetErrorHandler().ReportMatch(p)
						p.Consume()
					}
				}
				{
					p.SetState(81)
					p.expression(4)
				}

			case 8:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(82)

				if !(p.Precpred(p.GetParserRuleContext(), 2)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 2)", ""))
				}
				{
					p.SetState(83)
					p.Match(FCGSpikeParserLOGICAL_AND)
				}
				{
					p.SetState(84)
					p.expression(3)
				}

			case 9:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(85)

				if !(p.Precpred(p.GetParserRuleContext(), 1)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 1)", ""))
				}
				{
					p.SetState(86)
					p.Match(FCGSpikeParserLOGICAL_OR)
				}
				{
					p.SetState(87)
					p.expression(2)
				}

			case 10:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(88)

				if !(p.Precpred(p.GetParserRuleContext(), 14)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 14)", ""))
				}
				{
					p.SetState(89)
					p.Match(FCGSpikeParserAS)
				}
				{
					p.SetState(90)
					p.DomainType()
				}

			case 11:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(91)

				if !(p.Precpred(p.GetParserRuleContext(), 13)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 13)", ""))
				}
				{
					p.SetState(92)
					p.Match(FCGSpikeParserL_PAREN)
				}
				p.SetState(101)
				p.GetErrorHandler().Sync(p)
				_la = p.GetTokenStream().LA(1)

				if _la == FCGSpikeParserELEMENT || _la == FCGSpikeParserFROM || (((_la-38)&-(0x1f+1)) == 0 && ((1<<uint((_la-38)))&((1<<(FCGSpikeParserTHISENTITY-38))|(1<<(FCGSpikeParserGLOBALENTITY-38))|(1<<(FCGSpikeParserTYPEOF-38))|(1<<(FCGSpikeParserTYPE-38))|(1<<(FCGSpikeParserCOLOR-38))|(1<<(FCGSpikeParserLIST-38))|(1<<(FCGSpikeParserMAP-38))|(1<<(FCGSpikeParserLOC_STRING-38))|(1<<(FCGSpikeParserENTITY-38))|(1<<(FCGSpikeParserTRUE-38))|(1<<(FCGSpikeParserFALSE-38))|(1<<(FCGSpikeParserNIL_LIT-38))|(1<<(FCGSpikeParserIDENTIFIER-38))|(1<<(FCGSpikeParserL_PAREN-38))|(1<<(FCGSpikeParserL_CURLY-38)))) != 0) || (((_la-99)&-(0x1f+1)) == 0 && ((1<<uint((_la-99)))&((1<<(FCGSpikeParserEXCLAMATION-99))|(1<<(FCGSpikeParserBIT_NOT-99))|(1<<(FCGSpikeParserPLUS-99))|(1<<(FCGSpikeParserMINUS-99))|(1<<(FCGSpikeParserDECIMAL_LIT-99))|(1<<(FCGSpikeParserBINARY_LIT-99))|(1<<(FCGSpikeParserOCTAL_LIT-99))|(1<<(FCGSpikeParserHEX_LIT-99))|(1<<(FCGSpikeParserCOLOR_HEX_LIT-99))|(1<<(FCGSpikeParserFLOAT_LIT-99))|(1<<(FCGSpikeParserDECIMAL_FLOAT_LIT-99))|(1<<(FCGSpikeParserHEX_FLOAT_LIT-99))|(1<<(FCGSpikeParserIMAGINARY_LIT-99))|(1<<(FCGSpikeParserRUNE_LIT-99))|(1<<(FCGSpikeParserBYTE_VALUE-99))|(1<<(FCGSpikeParserOCTAL_BYTE_VALUE-99))|(1<<(FCGSpikeParserHEX_BYTE_VALUE-99))|(1<<(FCGSpikeParserLITTLE_U_VALUE-99))|(1<<(FCGSpikeParserBIG_U_VALUE-99))|(1<<(FCGSpikeParserRAW_STRING_LIT-99))|(1<<(FCGSpikeParserINTERPRETED_STRING_LIT-99)))) != 0) {
					{
						p.SetState(93)
						p.expression(0)
					}
					p.SetState(98)
					p.GetErrorHandler().Sync(p)
					_la = p.GetTokenStream().LA(1)

					for _la == FCGSpikeParserCOMMA {
						{
							p.SetState(94)
							p.Match(FCGSpikeParserCOMMA)
						}
						{
							p.SetState(95)
							p.expression(0)
						}

						p.SetState(100)
						p.GetErrorHandler().Sync(p)
						_la = p.GetTokenStream().LA(1)
					}

				}
				{
					p.SetState(103)
					p.Match(FCGSpikeParserR_PAREN)
				}

			case 12:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(104)

				if !(p.Precpred(p.GetParserRuleContext(), 12)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 12)", ""))
				}
				{
					p.SetState(105)
					p.Match(FCGSpikeParserDOT)
				}
				{
					p.SetState(106)
					p.QualifiedIdent()
				}

			case 13:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(107)

				if !(p.Precpred(p.GetParserRuleContext(), 11)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 11)", ""))
				}
				{
					p.SetState(108)
					p.Index()
				}

			case 14:
				localctx = NewExpressionContext(p, _parentctx, _parentState)
				p.PushNewRecursionContext(localctx, _startState, FCGSpikeParserRULE_expression)
				p.SetState(109)

				if !(p.Precpred(p.GetParserRuleContext(), 10)) {
					panic(antlr.NewFailedPredicateException(p, "p.Precpred(p.GetParserRuleContext(), 10)", ""))
				}
				{
					p.SetState(110)
					p.Match(FCGSpikeParserLESS)
				}
				{
					p.SetState(111)
					p.DomainType()
				}
				p.SetState(116)
				p.GetErrorHandler().Sync(p)
				_la = p.GetTokenStream().LA(1)

				for _la == FCGSpikeParserCOMMA {
					{
						p.SetState(112)
						p.Match(FCGSpikeParserCOMMA)
					}
					{
						p.SetState(113)
						p.DomainType()
					}

					p.SetState(118)
					p.GetErrorHandler().Sync(p)
					_la = p.GetTokenStream().LA(1)
				}
				{
					p.SetState(119)
					p.Match(FCGSpikeParserGREATER)
				}

			}

		}
		p.SetState(125)
		p.GetErrorHandler().Sync(p)
		_alt = p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 6, p.GetParserRuleContext())
	}

	return localctx
}

// IPrimaryExprContext is an interface to support dynamic dispatch.
type IPrimaryExprContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsPrimaryExprContext differentiates from other interfaces.
	IsPrimaryExprContext()
}

type PrimaryExprContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyPrimaryExprContext() *PrimaryExprContext {
	var p = new(PrimaryExprContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_primaryExpr
	return p
}

func (*PrimaryExprContext) IsPrimaryExprContext() {}

func NewPrimaryExprContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *PrimaryExprContext {
	var p = new(PrimaryExprContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_primaryExpr

	return p
}

func (s *PrimaryExprContext) GetParser() antlr.Parser { return s.parser }

func (s *PrimaryExprContext) Operand() IOperandContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IOperandContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IOperandContext)
}

func (s *PrimaryExprContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *PrimaryExprContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *PrimaryExprContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterPrimaryExpr(s)
	}
}

func (s *PrimaryExprContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitPrimaryExpr(s)
	}
}

func (p *FCGSpikeParser) PrimaryExpr() (localctx IPrimaryExprContext) {
	this := p
	_ = this

	localctx = NewPrimaryExprContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 4, FCGSpikeParserRULE_primaryExpr)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(126)
		p.Operand()
	}

	return localctx
}

// IOperandContext is an interface to support dynamic dispatch.
type IOperandContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsOperandContext differentiates from other interfaces.
	IsOperandContext()
}

type OperandContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyOperandContext() *OperandContext {
	var p = new(OperandContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_operand
	return p
}

func (*OperandContext) IsOperandContext() {}

func NewOperandContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *OperandContext {
	var p = new(OperandContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_operand

	return p
}

func (s *OperandContext) GetParser() antlr.Parser { return s.parser }

func (s *OperandContext) BasicLit() IBasicLitContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IBasicLitContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IBasicLitContext)
}

func (s *OperandContext) THISENTITY() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserTHISENTITY, 0)
}

func (s *OperandContext) GLOBALENTITY() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserGLOBALENTITY, 0)
}

func (s *OperandContext) ListV() IListVContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IListVContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IListVContext)
}

func (s *OperandContext) TupleV() ITupleVContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*ITupleVContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(ITupleVContext)
}

func (s *OperandContext) MapV() IMapVContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IMapVContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IMapVContext)
}

func (s *OperandContext) LocStrV() ILocStrVContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*ILocStrVContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(ILocStrVContext)
}

func (s *OperandContext) QualifiedIdent() IQualifiedIdentContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IQualifiedIdentContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IQualifiedIdentContext)
}

func (s *OperandContext) TypeofExpr() ITypeofExprContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*ITypeofExprContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(ITypeofExprContext)
}

func (s *OperandContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *OperandContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *OperandContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterOperand(s)
	}
}

func (s *OperandContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitOperand(s)
	}
}

func (p *FCGSpikeParser) Operand() (localctx IOperandContext) {
	this := p
	_ = this

	localctx = NewOperandContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 6, FCGSpikeParserRULE_operand)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.SetState(137)
	p.GetErrorHandler().Sync(p)
	switch p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 7, p.GetParserRuleContext()) {
	case 1:
		p.EnterOuterAlt(localctx, 1)
		{
			p.SetState(128)
			p.BasicLit()
		}

	case 2:
		p.EnterOuterAlt(localctx, 2)
		{
			p.SetState(129)
			p.Match(FCGSpikeParserTHISENTITY)
		}

	case 3:
		p.EnterOuterAlt(localctx, 3)
		{
			p.SetState(130)
			p.Match(FCGSpikeParserGLOBALENTITY)
		}

	case 4:
		p.EnterOuterAlt(localctx, 4)
		{
			p.SetState(131)
			p.ListV()
		}

	case 5:
		p.EnterOuterAlt(localctx, 5)
		{
			p.SetState(132)
			p.TupleV()
		}

	case 6:
		p.EnterOuterAlt(localctx, 6)
		{
			p.SetState(133)
			p.MapV()
		}

	case 7:
		p.EnterOuterAlt(localctx, 7)
		{
			p.SetState(134)
			p.LocStrV()
		}

	case 8:
		p.EnterOuterAlt(localctx, 8)
		{
			p.SetState(135)
			p.QualifiedIdent()
		}

	case 9:
		p.EnterOuterAlt(localctx, 9)
		{
			p.SetState(136)
			p.TypeofExpr()
		}

	}

	return localctx
}

// IBasicLitContext is an interface to support dynamic dispatch.
type IBasicLitContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsBasicLitContext differentiates from other interfaces.
	IsBasicLitContext()
}

type BasicLitContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyBasicLitContext() *BasicLitContext {
	var p = new(BasicLitContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_basicLit
	return p
}

func (*BasicLitContext) IsBasicLitContext() {}

func NewBasicLitContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *BasicLitContext {
	var p = new(BasicLitContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_basicLit

	return p
}

func (s *BasicLitContext) GetParser() antlr.Parser { return s.parser }

func (s *BasicLitContext) Integer() IIntegerContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IIntegerContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IIntegerContext)
}

func (s *BasicLitContext) COLOR_HEX_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOLOR_HEX_LIT, 0)
}

func (s *BasicLitContext) FLOAT_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserFLOAT_LIT, 0)
}

func (s *BasicLitContext) DECIMAL_FLOAT_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserDECIMAL_FLOAT_LIT, 0)
}

func (s *BasicLitContext) HEX_FLOAT_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserHEX_FLOAT_LIT, 0)
}

func (s *BasicLitContext) IMAGINARY_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserIMAGINARY_LIT, 0)
}

func (s *BasicLitContext) RUNE_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserRUNE_LIT, 0)
}

func (s *BasicLitContext) BYTE_VALUE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserBYTE_VALUE, 0)
}

func (s *BasicLitContext) OCTAL_BYTE_VALUE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserOCTAL_BYTE_VALUE, 0)
}

func (s *BasicLitContext) HEX_BYTE_VALUE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserHEX_BYTE_VALUE, 0)
}

func (s *BasicLitContext) LITTLE_U_VALUE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLITTLE_U_VALUE, 0)
}

func (s *BasicLitContext) BIG_U_VALUE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserBIG_U_VALUE, 0)
}

func (s *BasicLitContext) RAW_STRING_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserRAW_STRING_LIT, 0)
}

func (s *BasicLitContext) INTERPRETED_STRING_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserINTERPRETED_STRING_LIT, 0)
}

func (s *BasicLitContext) TRUE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserTRUE, 0)
}

func (s *BasicLitContext) FALSE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserFALSE, 0)
}

func (s *BasicLitContext) NIL_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserNIL_LIT, 0)
}

func (s *BasicLitContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *BasicLitContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *BasicLitContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterBasicLit(s)
	}
}

func (s *BasicLitContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitBasicLit(s)
	}
}

func (p *FCGSpikeParser) BasicLit() (localctx IBasicLitContext) {
	this := p
	_ = this

	localctx = NewBasicLitContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 8, FCGSpikeParserRULE_basicLit)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.SetState(156)
	p.GetErrorHandler().Sync(p)

	switch p.GetTokenStream().LA(1) {
	case FCGSpikeParserMINUS, FCGSpikeParserDECIMAL_LIT, FCGSpikeParserBINARY_LIT, FCGSpikeParserOCTAL_LIT, FCGSpikeParserHEX_LIT:
		p.EnterOuterAlt(localctx, 1)
		{
			p.SetState(139)
			p.Integer()
		}

	case FCGSpikeParserCOLOR_HEX_LIT:
		p.EnterOuterAlt(localctx, 2)
		{
			p.SetState(140)
			p.Match(FCGSpikeParserCOLOR_HEX_LIT)
		}

	case FCGSpikeParserFLOAT_LIT:
		p.EnterOuterAlt(localctx, 3)
		{
			p.SetState(141)
			p.Match(FCGSpikeParserFLOAT_LIT)
		}

	case FCGSpikeParserDECIMAL_FLOAT_LIT:
		p.EnterOuterAlt(localctx, 4)
		{
			p.SetState(142)
			p.Match(FCGSpikeParserDECIMAL_FLOAT_LIT)
		}

	case FCGSpikeParserHEX_FLOAT_LIT:
		p.EnterOuterAlt(localctx, 5)
		{
			p.SetState(143)
			p.Match(FCGSpikeParserHEX_FLOAT_LIT)
		}

	case FCGSpikeParserIMAGINARY_LIT:
		p.EnterOuterAlt(localctx, 6)
		{
			p.SetState(144)
			p.Match(FCGSpikeParserIMAGINARY_LIT)
		}

	case FCGSpikeParserRUNE_LIT:
		p.EnterOuterAlt(localctx, 7)
		{
			p.SetState(145)
			p.Match(FCGSpikeParserRUNE_LIT)
		}

	case FCGSpikeParserBYTE_VALUE:
		p.EnterOuterAlt(localctx, 8)
		{
			p.SetState(146)
			p.Match(FCGSpikeParserBYTE_VALUE)
		}

	case FCGSpikeParserOCTAL_BYTE_VALUE:
		p.EnterOuterAlt(localctx, 9)
		{
			p.SetState(147)
			p.Match(FCGSpikeParserOCTAL_BYTE_VALUE)
		}

	case FCGSpikeParserHEX_BYTE_VALUE:
		p.EnterOuterAlt(localctx, 10)
		{
			p.SetState(148)
			p.Match(FCGSpikeParserHEX_BYTE_VALUE)
		}

	case FCGSpikeParserLITTLE_U_VALUE:
		p.EnterOuterAlt(localctx, 11)
		{
			p.SetState(149)
			p.Match(FCGSpikeParserLITTLE_U_VALUE)
		}

	case FCGSpikeParserBIG_U_VALUE:
		p.EnterOuterAlt(localctx, 12)
		{
			p.SetState(150)
			p.Match(FCGSpikeParserBIG_U_VALUE)
		}

	case FCGSpikeParserRAW_STRING_LIT:
		p.EnterOuterAlt(localctx, 13)
		{
			p.SetState(151)
			p.Match(FCGSpikeParserRAW_STRING_LIT)
		}

	case FCGSpikeParserINTERPRETED_STRING_LIT:
		p.EnterOuterAlt(localctx, 14)
		{
			p.SetState(152)
			p.Match(FCGSpikeParserINTERPRETED_STRING_LIT)
		}

	case FCGSpikeParserTRUE:
		p.EnterOuterAlt(localctx, 15)
		{
			p.SetState(153)
			p.Match(FCGSpikeParserTRUE)
		}

	case FCGSpikeParserFALSE:
		p.EnterOuterAlt(localctx, 16)
		{
			p.SetState(154)
			p.Match(FCGSpikeParserFALSE)
		}

	case FCGSpikeParserNIL_LIT:
		p.EnterOuterAlt(localctx, 17)
		{
			p.SetState(155)
			p.Match(FCGSpikeParserNIL_LIT)
		}

	default:
		panic(antlr.NewNoViableAltException(p, nil, nil, nil, nil, nil))
	}

	return localctx
}

// IIntegerContext is an interface to support dynamic dispatch.
type IIntegerContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsIntegerContext differentiates from other interfaces.
	IsIntegerContext()
}

type IntegerContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyIntegerContext() *IntegerContext {
	var p = new(IntegerContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_integer
	return p
}

func (*IntegerContext) IsIntegerContext() {}

func NewIntegerContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *IntegerContext {
	var p = new(IntegerContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_integer

	return p
}

func (s *IntegerContext) GetParser() antlr.Parser { return s.parser }

func (s *IntegerContext) DECIMAL_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserDECIMAL_LIT, 0)
}

func (s *IntegerContext) BINARY_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserBINARY_LIT, 0)
}

func (s *IntegerContext) OCTAL_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserOCTAL_LIT, 0)
}

func (s *IntegerContext) HEX_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserHEX_LIT, 0)
}

func (s *IntegerContext) MINUS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserMINUS, 0)
}

func (s *IntegerContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *IntegerContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *IntegerContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterInteger(s)
	}
}

func (s *IntegerContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitInteger(s)
	}
}

func (p *FCGSpikeParser) Integer() (localctx IIntegerContext) {
	this := p
	_ = this

	localctx = NewIntegerContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 10, FCGSpikeParserRULE_integer)
	var _la int

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	p.SetState(159)
	p.GetErrorHandler().Sync(p)
	_la = p.GetTokenStream().LA(1)

	if _la == FCGSpikeParserMINUS {
		{
			p.SetState(158)
			p.Match(FCGSpikeParserMINUS)
		}

	}
	{
		p.SetState(161)
		_la = p.GetTokenStream().LA(1)

		if !(((_la-104)&-(0x1f+1)) == 0 && ((1<<uint((_la-104)))&((1<<(FCGSpikeParserDECIMAL_LIT-104))|(1<<(FCGSpikeParserBINARY_LIT-104))|(1<<(FCGSpikeParserOCTAL_LIT-104))|(1<<(FCGSpikeParserHEX_LIT-104)))) != 0) {
			p.GetErrorHandler().RecoverInline(p)
		} else {
			p.GetErrorHandler().ReportMatch(p)
			p.Consume()
		}
	}

	return localctx
}

// ITypeofExprContext is an interface to support dynamic dispatch.
type ITypeofExprContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsTypeofExprContext differentiates from other interfaces.
	IsTypeofExprContext()
}

type TypeofExprContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyTypeofExprContext() *TypeofExprContext {
	var p = new(TypeofExprContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_typeofExpr
	return p
}

func (*TypeofExprContext) IsTypeofExprContext() {}

func NewTypeofExprContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *TypeofExprContext {
	var p = new(TypeofExprContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_typeofExpr

	return p
}

func (s *TypeofExprContext) GetParser() antlr.Parser { return s.parser }

func (s *TypeofExprContext) TYPEOF() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserTYPEOF, 0)
}

func (s *TypeofExprContext) L_PAREN() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserL_PAREN, 0)
}

func (s *TypeofExprContext) DomainType() IDomainTypeContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IDomainTypeContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IDomainTypeContext)
}

func (s *TypeofExprContext) R_PAREN() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserR_PAREN, 0)
}

func (s *TypeofExprContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *TypeofExprContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *TypeofExprContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterTypeofExpr(s)
	}
}

func (s *TypeofExprContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitTypeofExpr(s)
	}
}

func (p *FCGSpikeParser) TypeofExpr() (localctx ITypeofExprContext) {
	this := p
	_ = this

	localctx = NewTypeofExprContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 12, FCGSpikeParserRULE_typeofExpr)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(163)
		p.Match(FCGSpikeParserTYPEOF)
	}
	{
		p.SetState(164)
		p.Match(FCGSpikeParserL_PAREN)
	}
	{
		p.SetState(165)
		p.DomainType()
	}
	{
		p.SetState(166)
		p.Match(FCGSpikeParserR_PAREN)
	}

	return localctx
}

// IGeneral_identifier_tokenContext is an interface to support dynamic dispatch.
type IGeneral_identifier_tokenContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsGeneral_identifier_tokenContext differentiates from other interfaces.
	IsGeneral_identifier_tokenContext()
}

type General_identifier_tokenContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyGeneral_identifier_tokenContext() *General_identifier_tokenContext {
	var p = new(General_identifier_tokenContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_general_identifier_token
	return p
}

func (*General_identifier_tokenContext) IsGeneral_identifier_tokenContext() {}

func NewGeneral_identifier_tokenContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *General_identifier_tokenContext {
	var p = new(General_identifier_tokenContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_general_identifier_token

	return p
}

func (s *General_identifier_tokenContext) GetParser() antlr.Parser { return s.parser }

func (s *General_identifier_tokenContext) IDENTIFIER() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserIDENTIFIER, 0)
}

func (s *General_identifier_tokenContext) LIST() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLIST, 0)
}

func (s *General_identifier_tokenContext) MAP() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserMAP, 0)
}

func (s *General_identifier_tokenContext) COLOR() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOLOR, 0)
}

func (s *General_identifier_tokenContext) ENTITY() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserENTITY, 0)
}

func (s *General_identifier_tokenContext) TYPE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserTYPE, 0)
}

func (s *General_identifier_tokenContext) ELEMENT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserELEMENT, 0)
}

func (s *General_identifier_tokenContext) FROM() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserFROM, 0)
}

func (s *General_identifier_tokenContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *General_identifier_tokenContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *General_identifier_tokenContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterGeneral_identifier_token(s)
	}
}

func (s *General_identifier_tokenContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitGeneral_identifier_token(s)
	}
}

func (p *FCGSpikeParser) General_identifier_token() (localctx IGeneral_identifier_tokenContext) {
	this := p
	_ = this

	localctx = NewGeneral_identifier_tokenContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 14, FCGSpikeParserRULE_general_identifier_token)
	var _la int

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(168)
		_la = p.GetTokenStream().LA(1)

		if !(_la == FCGSpikeParserELEMENT || _la == FCGSpikeParserFROM || (((_la-43)&-(0x1f+1)) == 0 && ((1<<uint((_la-43)))&((1<<(FCGSpikeParserTYPE-43))|(1<<(FCGSpikeParserCOLOR-43))|(1<<(FCGSpikeParserLIST-43))|(1<<(FCGSpikeParserMAP-43))|(1<<(FCGSpikeParserENTITY-43))|(1<<(FCGSpikeParserIDENTIFIER-43)))) != 0)) {
			p.GetErrorHandler().RecoverInline(p)
		} else {
			p.GetErrorHandler().ReportMatch(p)
			p.Consume()
		}
	}

	return localctx
}

// IQualifiedIdentContext is an interface to support dynamic dispatch.
type IQualifiedIdentContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsQualifiedIdentContext differentiates from other interfaces.
	IsQualifiedIdentContext()
}

type QualifiedIdentContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyQualifiedIdentContext() *QualifiedIdentContext {
	var p = new(QualifiedIdentContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_qualifiedIdent
	return p
}

func (*QualifiedIdentContext) IsQualifiedIdentContext() {}

func NewQualifiedIdentContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *QualifiedIdentContext {
	var p = new(QualifiedIdentContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_qualifiedIdent

	return p
}

func (s *QualifiedIdentContext) GetParser() antlr.Parser { return s.parser }

func (s *QualifiedIdentContext) General_identifier_token() IGeneral_identifier_tokenContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IGeneral_identifier_tokenContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IGeneral_identifier_tokenContext)
}

func (s *QualifiedIdentContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *QualifiedIdentContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *QualifiedIdentContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterQualifiedIdent(s)
	}
}

func (s *QualifiedIdentContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitQualifiedIdent(s)
	}
}

func (p *FCGSpikeParser) QualifiedIdent() (localctx IQualifiedIdentContext) {
	this := p
	_ = this

	localctx = NewQualifiedIdentContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 16, FCGSpikeParserRULE_qualifiedIdent)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(170)
		p.General_identifier_token()
	}

	return localctx
}

// IIndexContext is an interface to support dynamic dispatch.
type IIndexContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsIndexContext differentiates from other interfaces.
	IsIndexContext()
}

type IndexContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyIndexContext() *IndexContext {
	var p = new(IndexContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_index
	return p
}

func (*IndexContext) IsIndexContext() {}

func NewIndexContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *IndexContext {
	var p = new(IndexContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_index

	return p
}

func (s *IndexContext) GetParser() antlr.Parser { return s.parser }

func (s *IndexContext) L_BRACKET() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserL_BRACKET, 0)
}

func (s *IndexContext) Expression() IExpressionContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IExpressionContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IExpressionContext)
}

func (s *IndexContext) R_BRACKET() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserR_BRACKET, 0)
}

func (s *IndexContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *IndexContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *IndexContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterIndex(s)
	}
}

func (s *IndexContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitIndex(s)
	}
}

func (p *FCGSpikeParser) Index() (localctx IIndexContext) {
	this := p
	_ = this

	localctx = NewIndexContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 18, FCGSpikeParserRULE_index)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(172)
		p.Match(FCGSpikeParserL_BRACKET)
	}
	{
		p.SetState(173)
		p.expression(0)
	}
	{
		p.SetState(174)
		p.Match(FCGSpikeParserR_BRACKET)
	}

	return localctx
}

// IOutVarArgExprContext is an interface to support dynamic dispatch.
type IOutVarArgExprContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsOutVarArgExprContext differentiates from other interfaces.
	IsOutVarArgExprContext()
}

type OutVarArgExprContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyOutVarArgExprContext() *OutVarArgExprContext {
	var p = new(OutVarArgExprContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_outVarArgExpr
	return p
}

func (*OutVarArgExprContext) IsOutVarArgExprContext() {}

func NewOutVarArgExprContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *OutVarArgExprContext {
	var p = new(OutVarArgExprContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_outVarArgExpr

	return p
}

func (s *OutVarArgExprContext) GetParser() antlr.Parser { return s.parser }

func (s *OutVarArgExprContext) OUT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserOUT, 0)
}

func (s *OutVarArgExprContext) QualifiedIdent() IQualifiedIdentContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IQualifiedIdentContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IQualifiedIdentContext)
}

func (s *OutVarArgExprContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *OutVarArgExprContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *OutVarArgExprContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterOutVarArgExpr(s)
	}
}

func (s *OutVarArgExprContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitOutVarArgExpr(s)
	}
}

func (p *FCGSpikeParser) OutVarArgExpr() (localctx IOutVarArgExprContext) {
	this := p
	_ = this

	localctx = NewOutVarArgExprContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 20, FCGSpikeParserRULE_outVarArgExpr)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(176)
		p.Match(FCGSpikeParserOUT)
	}
	{
		p.SetState(177)
		p.QualifiedIdent()
	}

	return localctx
}

// IListVContext is an interface to support dynamic dispatch.
type IListVContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsListVContext differentiates from other interfaces.
	IsListVContext()
}

type ListVContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyListVContext() *ListVContext {
	var p = new(ListVContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_listV
	return p
}

func (*ListVContext) IsListVContext() {}

func NewListVContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *ListVContext {
	var p = new(ListVContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_listV

	return p
}

func (s *ListVContext) GetParser() antlr.Parser { return s.parser }

func (s *ListVContext) L_CURLY() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserL_CURLY, 0)
}

func (s *ListVContext) R_CURLY() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserR_CURLY, 0)
}

func (s *ListVContext) LIST() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLIST, 0)
}

func (s *ListVContext) LESS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLESS, 0)
}

func (s *ListVContext) DomainType() IDomainTypeContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IDomainTypeContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IDomainTypeContext)
}

func (s *ListVContext) GREATER() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserGREATER, 0)
}

func (s *ListVContext) AllExpression() []IExpressionContext {
	var ts = s.GetTypedRuleContexts(reflect.TypeOf((*IExpressionContext)(nil)).Elem())
	var tst = make([]IExpressionContext, len(ts))

	for i, t := range ts {
		if t != nil {
			tst[i] = t.(IExpressionContext)
		}
	}

	return tst
}

func (s *ListVContext) Expression(i int) IExpressionContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IExpressionContext)(nil)).Elem(), i)

	if t == nil {
		return nil
	}

	return t.(IExpressionContext)
}

func (s *ListVContext) AllCOMMA() []antlr.TerminalNode {
	return s.GetTokens(FCGSpikeParserCOMMA)
}

func (s *ListVContext) COMMA(i int) antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOMMA, i)
}

func (s *ListVContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *ListVContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *ListVContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterListV(s)
	}
}

func (s *ListVContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitListV(s)
	}
}

func (p *FCGSpikeParser) ListV() (localctx IListVContext) {
	this := p
	_ = this

	localctx = NewListVContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 22, FCGSpikeParserRULE_listV)
	var _la int

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	p.SetState(184)
	p.GetErrorHandler().Sync(p)
	_la = p.GetTokenStream().LA(1)

	if _la == FCGSpikeParserLIST {
		{
			p.SetState(179)
			p.Match(FCGSpikeParserLIST)
		}
		{
			p.SetState(180)
			p.Match(FCGSpikeParserLESS)
		}
		{
			p.SetState(181)
			p.DomainType()
		}
		{
			p.SetState(182)
			p.Match(FCGSpikeParserGREATER)
		}

	}
	{
		p.SetState(186)
		p.Match(FCGSpikeParserL_CURLY)
	}
	p.SetState(195)
	p.GetErrorHandler().Sync(p)
	_la = p.GetTokenStream().LA(1)

	if _la == FCGSpikeParserELEMENT || _la == FCGSpikeParserFROM || (((_la-38)&-(0x1f+1)) == 0 && ((1<<uint((_la-38)))&((1<<(FCGSpikeParserTHISENTITY-38))|(1<<(FCGSpikeParserGLOBALENTITY-38))|(1<<(FCGSpikeParserTYPEOF-38))|(1<<(FCGSpikeParserTYPE-38))|(1<<(FCGSpikeParserCOLOR-38))|(1<<(FCGSpikeParserLIST-38))|(1<<(FCGSpikeParserMAP-38))|(1<<(FCGSpikeParserLOC_STRING-38))|(1<<(FCGSpikeParserENTITY-38))|(1<<(FCGSpikeParserTRUE-38))|(1<<(FCGSpikeParserFALSE-38))|(1<<(FCGSpikeParserNIL_LIT-38))|(1<<(FCGSpikeParserIDENTIFIER-38))|(1<<(FCGSpikeParserL_PAREN-38))|(1<<(FCGSpikeParserL_CURLY-38)))) != 0) || (((_la-99)&-(0x1f+1)) == 0 && ((1<<uint((_la-99)))&((1<<(FCGSpikeParserEXCLAMATION-99))|(1<<(FCGSpikeParserBIT_NOT-99))|(1<<(FCGSpikeParserPLUS-99))|(1<<(FCGSpikeParserMINUS-99))|(1<<(FCGSpikeParserDECIMAL_LIT-99))|(1<<(FCGSpikeParserBINARY_LIT-99))|(1<<(FCGSpikeParserOCTAL_LIT-99))|(1<<(FCGSpikeParserHEX_LIT-99))|(1<<(FCGSpikeParserCOLOR_HEX_LIT-99))|(1<<(FCGSpikeParserFLOAT_LIT-99))|(1<<(FCGSpikeParserDECIMAL_FLOAT_LIT-99))|(1<<(FCGSpikeParserHEX_FLOAT_LIT-99))|(1<<(FCGSpikeParserIMAGINARY_LIT-99))|(1<<(FCGSpikeParserRUNE_LIT-99))|(1<<(FCGSpikeParserBYTE_VALUE-99))|(1<<(FCGSpikeParserOCTAL_BYTE_VALUE-99))|(1<<(FCGSpikeParserHEX_BYTE_VALUE-99))|(1<<(FCGSpikeParserLITTLE_U_VALUE-99))|(1<<(FCGSpikeParserBIG_U_VALUE-99))|(1<<(FCGSpikeParserRAW_STRING_LIT-99))|(1<<(FCGSpikeParserINTERPRETED_STRING_LIT-99)))) != 0) {
		{
			p.SetState(187)
			p.expression(0)
		}
		p.SetState(192)
		p.GetErrorHandler().Sync(p)
		_la = p.GetTokenStream().LA(1)

		for _la == FCGSpikeParserCOMMA {
			{
				p.SetState(188)
				p.Match(FCGSpikeParserCOMMA)
			}
			{
				p.SetState(189)
				p.expression(0)
			}

			p.SetState(194)
			p.GetErrorHandler().Sync(p)
			_la = p.GetTokenStream().LA(1)
		}

	}
	{
		p.SetState(197)
		p.Match(FCGSpikeParserR_CURLY)
	}

	return localctx
}

// ITupleVContext is an interface to support dynamic dispatch.
type ITupleVContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsTupleVContext differentiates from other interfaces.
	IsTupleVContext()
}

type TupleVContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyTupleVContext() *TupleVContext {
	var p = new(TupleVContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_tupleV
	return p
}

func (*TupleVContext) IsTupleVContext() {}

func NewTupleVContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *TupleVContext {
	var p = new(TupleVContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_tupleV

	return p
}

func (s *TupleVContext) GetParser() antlr.Parser { return s.parser }

func (s *TupleVContext) L_PAREN() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserL_PAREN, 0)
}

func (s *TupleVContext) R_PAREN() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserR_PAREN, 0)
}

func (s *TupleVContext) AllExpression() []IExpressionContext {
	var ts = s.GetTypedRuleContexts(reflect.TypeOf((*IExpressionContext)(nil)).Elem())
	var tst = make([]IExpressionContext, len(ts))

	for i, t := range ts {
		if t != nil {
			tst[i] = t.(IExpressionContext)
		}
	}

	return tst
}

func (s *TupleVContext) Expression(i int) IExpressionContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IExpressionContext)(nil)).Elem(), i)

	if t == nil {
		return nil
	}

	return t.(IExpressionContext)
}

func (s *TupleVContext) AllCOMMA() []antlr.TerminalNode {
	return s.GetTokens(FCGSpikeParserCOMMA)
}

func (s *TupleVContext) COMMA(i int) antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOMMA, i)
}

func (s *TupleVContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *TupleVContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *TupleVContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterTupleV(s)
	}
}

func (s *TupleVContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitTupleV(s)
	}
}

func (p *FCGSpikeParser) TupleV() (localctx ITupleVContext) {
	this := p
	_ = this

	localctx = NewTupleVContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 24, FCGSpikeParserRULE_tupleV)
	var _la int

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(199)
		p.Match(FCGSpikeParserL_PAREN)
	}
	p.SetState(208)
	p.GetErrorHandler().Sync(p)
	_la = p.GetTokenStream().LA(1)

	if _la == FCGSpikeParserELEMENT || _la == FCGSpikeParserFROM || (((_la-38)&-(0x1f+1)) == 0 && ((1<<uint((_la-38)))&((1<<(FCGSpikeParserTHISENTITY-38))|(1<<(FCGSpikeParserGLOBALENTITY-38))|(1<<(FCGSpikeParserTYPEOF-38))|(1<<(FCGSpikeParserTYPE-38))|(1<<(FCGSpikeParserCOLOR-38))|(1<<(FCGSpikeParserLIST-38))|(1<<(FCGSpikeParserMAP-38))|(1<<(FCGSpikeParserLOC_STRING-38))|(1<<(FCGSpikeParserENTITY-38))|(1<<(FCGSpikeParserTRUE-38))|(1<<(FCGSpikeParserFALSE-38))|(1<<(FCGSpikeParserNIL_LIT-38))|(1<<(FCGSpikeParserIDENTIFIER-38))|(1<<(FCGSpikeParserL_PAREN-38))|(1<<(FCGSpikeParserL_CURLY-38)))) != 0) || (((_la-99)&-(0x1f+1)) == 0 && ((1<<uint((_la-99)))&((1<<(FCGSpikeParserEXCLAMATION-99))|(1<<(FCGSpikeParserBIT_NOT-99))|(1<<(FCGSpikeParserPLUS-99))|(1<<(FCGSpikeParserMINUS-99))|(1<<(FCGSpikeParserDECIMAL_LIT-99))|(1<<(FCGSpikeParserBINARY_LIT-99))|(1<<(FCGSpikeParserOCTAL_LIT-99))|(1<<(FCGSpikeParserHEX_LIT-99))|(1<<(FCGSpikeParserCOLOR_HEX_LIT-99))|(1<<(FCGSpikeParserFLOAT_LIT-99))|(1<<(FCGSpikeParserDECIMAL_FLOAT_LIT-99))|(1<<(FCGSpikeParserHEX_FLOAT_LIT-99))|(1<<(FCGSpikeParserIMAGINARY_LIT-99))|(1<<(FCGSpikeParserRUNE_LIT-99))|(1<<(FCGSpikeParserBYTE_VALUE-99))|(1<<(FCGSpikeParserOCTAL_BYTE_VALUE-99))|(1<<(FCGSpikeParserHEX_BYTE_VALUE-99))|(1<<(FCGSpikeParserLITTLE_U_VALUE-99))|(1<<(FCGSpikeParserBIG_U_VALUE-99))|(1<<(FCGSpikeParserRAW_STRING_LIT-99))|(1<<(FCGSpikeParserINTERPRETED_STRING_LIT-99)))) != 0) {
		{
			p.SetState(200)
			p.expression(0)
		}
		p.SetState(205)
		p.GetErrorHandler().Sync(p)
		_la = p.GetTokenStream().LA(1)

		for _la == FCGSpikeParserCOMMA {
			{
				p.SetState(201)
				p.Match(FCGSpikeParserCOMMA)
			}
			{
				p.SetState(202)
				p.expression(0)
			}

			p.SetState(207)
			p.GetErrorHandler().Sync(p)
			_la = p.GetTokenStream().LA(1)
		}

	}
	{
		p.SetState(210)
		p.Match(FCGSpikeParserR_PAREN)
	}

	return localctx
}

// IMapVContext is an interface to support dynamic dispatch.
type IMapVContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsMapVContext differentiates from other interfaces.
	IsMapVContext()
}

type MapVContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyMapVContext() *MapVContext {
	var p = new(MapVContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_mapV
	return p
}

func (*MapVContext) IsMapVContext() {}

func NewMapVContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *MapVContext {
	var p = new(MapVContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_mapV

	return p
}

func (s *MapVContext) GetParser() antlr.Parser { return s.parser }

func (s *MapVContext) L_CURLY() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserL_CURLY, 0)
}

func (s *MapVContext) R_CURLY() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserR_CURLY, 0)
}

func (s *MapVContext) AllExpression() []IExpressionContext {
	var ts = s.GetTypedRuleContexts(reflect.TypeOf((*IExpressionContext)(nil)).Elem())
	var tst = make([]IExpressionContext, len(ts))

	for i, t := range ts {
		if t != nil {
			tst[i] = t.(IExpressionContext)
		}
	}

	return tst
}

func (s *MapVContext) Expression(i int) IExpressionContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IExpressionContext)(nil)).Elem(), i)

	if t == nil {
		return nil
	}

	return t.(IExpressionContext)
}

func (s *MapVContext) AllCOLON() []antlr.TerminalNode {
	return s.GetTokens(FCGSpikeParserCOLON)
}

func (s *MapVContext) COLON(i int) antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOLON, i)
}

func (s *MapVContext) AllCOMMA() []antlr.TerminalNode {
	return s.GetTokens(FCGSpikeParserCOMMA)
}

func (s *MapVContext) COMMA(i int) antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOMMA, i)
}

func (s *MapVContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *MapVContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *MapVContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterMapV(s)
	}
}

func (s *MapVContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitMapV(s)
	}
}

func (p *FCGSpikeParser) MapV() (localctx IMapVContext) {
	this := p
	_ = this

	localctx = NewMapVContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 26, FCGSpikeParserRULE_mapV)
	var _la int

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(212)
		p.Match(FCGSpikeParserL_CURLY)
	}
	p.SetState(226)
	p.GetErrorHandler().Sync(p)
	_la = p.GetTokenStream().LA(1)

	if _la == FCGSpikeParserELEMENT || _la == FCGSpikeParserFROM || (((_la-38)&-(0x1f+1)) == 0 && ((1<<uint((_la-38)))&((1<<(FCGSpikeParserTHISENTITY-38))|(1<<(FCGSpikeParserGLOBALENTITY-38))|(1<<(FCGSpikeParserTYPEOF-38))|(1<<(FCGSpikeParserTYPE-38))|(1<<(FCGSpikeParserCOLOR-38))|(1<<(FCGSpikeParserLIST-38))|(1<<(FCGSpikeParserMAP-38))|(1<<(FCGSpikeParserLOC_STRING-38))|(1<<(FCGSpikeParserENTITY-38))|(1<<(FCGSpikeParserTRUE-38))|(1<<(FCGSpikeParserFALSE-38))|(1<<(FCGSpikeParserNIL_LIT-38))|(1<<(FCGSpikeParserIDENTIFIER-38))|(1<<(FCGSpikeParserL_PAREN-38))|(1<<(FCGSpikeParserL_CURLY-38)))) != 0) || (((_la-99)&-(0x1f+1)) == 0 && ((1<<uint((_la-99)))&((1<<(FCGSpikeParserEXCLAMATION-99))|(1<<(FCGSpikeParserBIT_NOT-99))|(1<<(FCGSpikeParserPLUS-99))|(1<<(FCGSpikeParserMINUS-99))|(1<<(FCGSpikeParserDECIMAL_LIT-99))|(1<<(FCGSpikeParserBINARY_LIT-99))|(1<<(FCGSpikeParserOCTAL_LIT-99))|(1<<(FCGSpikeParserHEX_LIT-99))|(1<<(FCGSpikeParserCOLOR_HEX_LIT-99))|(1<<(FCGSpikeParserFLOAT_LIT-99))|(1<<(FCGSpikeParserDECIMAL_FLOAT_LIT-99))|(1<<(FCGSpikeParserHEX_FLOAT_LIT-99))|(1<<(FCGSpikeParserIMAGINARY_LIT-99))|(1<<(FCGSpikeParserRUNE_LIT-99))|(1<<(FCGSpikeParserBYTE_VALUE-99))|(1<<(FCGSpikeParserOCTAL_BYTE_VALUE-99))|(1<<(FCGSpikeParserHEX_BYTE_VALUE-99))|(1<<(FCGSpikeParserLITTLE_U_VALUE-99))|(1<<(FCGSpikeParserBIG_U_VALUE-99))|(1<<(FCGSpikeParserRAW_STRING_LIT-99))|(1<<(FCGSpikeParserINTERPRETED_STRING_LIT-99)))) != 0) {
		{
			p.SetState(213)
			p.expression(0)
		}
		{
			p.SetState(214)
			p.Match(FCGSpikeParserCOLON)
		}
		{
			p.SetState(215)
			p.expression(0)
		}
		p.SetState(223)
		p.GetErrorHandler().Sync(p)
		_la = p.GetTokenStream().LA(1)

		for _la == FCGSpikeParserCOMMA {
			{
				p.SetState(216)
				p.Match(FCGSpikeParserCOMMA)
			}
			{
				p.SetState(217)
				p.expression(0)
			}
			{
				p.SetState(218)
				p.Match(FCGSpikeParserCOLON)
			}
			{
				p.SetState(219)
				p.expression(0)
			}

			p.SetState(225)
			p.GetErrorHandler().Sync(p)
			_la = p.GetTokenStream().LA(1)
		}

	}
	{
		p.SetState(228)
		p.Match(FCGSpikeParserR_CURLY)
	}

	return localctx
}

// ILocStrVContext is an interface to support dynamic dispatch.
type ILocStrVContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsLocStrVContext differentiates from other interfaces.
	IsLocStrVContext()
}

type LocStrVContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyLocStrVContext() *LocStrVContext {
	var p = new(LocStrVContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_locStrV
	return p
}

func (*LocStrVContext) IsLocStrVContext() {}

func NewLocStrVContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *LocStrVContext {
	var p = new(LocStrVContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_locStrV

	return p
}

func (s *LocStrVContext) GetParser() antlr.Parser { return s.parser }

func (s *LocStrVContext) LOC_STRING() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLOC_STRING, 0)
}

func (s *LocStrVContext) L_PAREN() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserL_PAREN, 0)
}

func (s *LocStrVContext) R_PAREN() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserR_PAREN, 0)
}

func (s *LocStrVContext) INTERPRETED_STRING_LIT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserINTERPRETED_STRING_LIT, 0)
}

func (s *LocStrVContext) IDENTIFIER() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserIDENTIFIER, 0)
}

func (s *LocStrVContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *LocStrVContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *LocStrVContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterLocStrV(s)
	}
}

func (s *LocStrVContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitLocStrV(s)
	}
}

func (p *FCGSpikeParser) LocStrV() (localctx ILocStrVContext) {
	this := p
	_ = this

	localctx = NewLocStrVContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 28, FCGSpikeParserRULE_locStrV)
	var _la int

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	{
		p.SetState(230)
		p.Match(FCGSpikeParserLOC_STRING)
	}
	{
		p.SetState(231)
		p.Match(FCGSpikeParserL_PAREN)
	}
	{
		p.SetState(232)
		_la = p.GetTokenStream().LA(1)

		if !(_la == FCGSpikeParserIDENTIFIER || _la == FCGSpikeParserINTERPRETED_STRING_LIT) {
			p.GetErrorHandler().RecoverInline(p)
		} else {
			p.GetErrorHandler().ReportMatch(p)
			p.Consume()
		}
	}
	{
		p.SetState(233)
		p.Match(FCGSpikeParserR_PAREN)
	}

	return localctx
}

// IExpressionBitShiftOpContext is an interface to support dynamic dispatch.
type IExpressionBitShiftOpContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsExpressionBitShiftOpContext differentiates from other interfaces.
	IsExpressionBitShiftOpContext()
}

type ExpressionBitShiftOpContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyExpressionBitShiftOpContext() *ExpressionBitShiftOpContext {
	var p = new(ExpressionBitShiftOpContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_expressionBitShiftOp
	return p
}

func (*ExpressionBitShiftOpContext) IsExpressionBitShiftOpContext() {}

func NewExpressionBitShiftOpContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *ExpressionBitShiftOpContext {
	var p = new(ExpressionBitShiftOpContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_expressionBitShiftOp

	return p
}

func (s *ExpressionBitShiftOpContext) GetParser() antlr.Parser { return s.parser }

func (s *ExpressionBitShiftOpContext) AllLESS() []antlr.TerminalNode {
	return s.GetTokens(FCGSpikeParserLESS)
}

func (s *ExpressionBitShiftOpContext) LESS(i int) antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLESS, i)
}

func (s *ExpressionBitShiftOpContext) AllGREATER() []antlr.TerminalNode {
	return s.GetTokens(FCGSpikeParserGREATER)
}

func (s *ExpressionBitShiftOpContext) GREATER(i int) antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserGREATER, i)
}

func (s *ExpressionBitShiftOpContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *ExpressionBitShiftOpContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *ExpressionBitShiftOpContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterExpressionBitShiftOp(s)
	}
}

func (s *ExpressionBitShiftOpContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitExpressionBitShiftOp(s)
	}
}

func (p *FCGSpikeParser) ExpressionBitShiftOp() (localctx IExpressionBitShiftOpContext) {
	this := p
	_ = this

	localctx = NewExpressionBitShiftOpContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 30, FCGSpikeParserRULE_expressionBitShiftOp)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.SetState(239)
	p.GetErrorHandler().Sync(p)

	switch p.GetTokenStream().LA(1) {
	case FCGSpikeParserLESS:
		p.EnterOuterAlt(localctx, 1)
		{
			p.SetState(235)
			p.Match(FCGSpikeParserLESS)
		}
		{
			p.SetState(236)
			p.Match(FCGSpikeParserLESS)
		}

	case FCGSpikeParserGREATER:
		p.EnterOuterAlt(localctx, 2)
		{
			p.SetState(237)
			p.Match(FCGSpikeParserGREATER)
		}
		{
			p.SetState(238)
			p.Match(FCGSpikeParserGREATER)
		}

	default:
		panic(antlr.NewNoViableAltException(p, nil, nil, nil, nil, nil))
	}

	return localctx
}

// IDomainTypeContext is an interface to support dynamic dispatch.
type IDomainTypeContext interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsDomainTypeContext differentiates from other interfaces.
	IsDomainTypeContext()
}

type DomainTypeContext struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyDomainTypeContext() *DomainTypeContext {
	var p = new(DomainTypeContext)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_domainType
	return p
}

func (*DomainTypeContext) IsDomainTypeContext() {}

func NewDomainTypeContext(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *DomainTypeContext {
	var p = new(DomainTypeContext)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_domainType

	return p
}

func (s *DomainTypeContext) GetParser() antlr.Parser { return s.parser }

func (s *DomainTypeContext) Type_() IType_Context {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IType_Context)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IType_Context)
}

func (s *DomainTypeContext) QualifiedIdent() IQualifiedIdentContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IQualifiedIdentContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IQualifiedIdentContext)
}

func (s *DomainTypeContext) DOT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserDOT, 0)
}

func (s *DomainTypeContext) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *DomainTypeContext) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *DomainTypeContext) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterDomainType(s)
	}
}

func (s *DomainTypeContext) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitDomainType(s)
	}
}

func (p *FCGSpikeParser) DomainType() (localctx IDomainTypeContext) {
	this := p
	_ = this

	localctx = NewDomainTypeContext(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 32, FCGSpikeParserRULE_domainType)

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.EnterOuterAlt(localctx, 1)
	p.SetState(244)
	p.GetErrorHandler().Sync(p)

	if p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 18, p.GetParserRuleContext()) == 1 {
		{
			p.SetState(241)
			p.QualifiedIdent()
		}
		{
			p.SetState(242)
			p.Match(FCGSpikeParserDOT)
		}

	}
	{
		p.SetState(246)
		p.Type_()
	}

	return localctx
}

// IType_Context is an interface to support dynamic dispatch.
type IType_Context interface {
	antlr.ParserRuleContext

	// GetParser returns the parser.
	GetParser() antlr.Parser

	// IsType_Context differentiates from other interfaces.
	IsType_Context()
}

type Type_Context struct {
	*antlr.BaseParserRuleContext
	parser antlr.Parser
}

func NewEmptyType_Context() *Type_Context {
	var p = new(Type_Context)
	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(nil, -1)
	p.RuleIndex = FCGSpikeParserRULE_type_
	return p
}

func (*Type_Context) IsType_Context() {}

func NewType_Context(parser antlr.Parser, parent antlr.ParserRuleContext, invokingState int) *Type_Context {
	var p = new(Type_Context)

	p.BaseParserRuleContext = antlr.NewBaseParserRuleContext(parent, invokingState)

	p.parser = parser
	p.RuleIndex = FCGSpikeParserRULE_type_

	return p
}

func (s *Type_Context) GetParser() antlr.Parser { return s.parser }

func (s *Type_Context) BOOL() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserBOOL, 0)
}

func (s *Type_Context) INT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserINT, 0)
}

func (s *Type_Context) INT64() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserINT64, 0)
}

func (s *Type_Context) FLOAT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserFLOAT, 0)
}

func (s *Type_Context) STRING() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserSTRING, 0)
}

func (s *Type_Context) OBJECT() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserOBJECT, 0)
}

func (s *Type_Context) COLOR() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOLOR, 0)
}

func (s *Type_Context) VECTOR2() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserVECTOR2, 0)
}

func (s *Type_Context) VECTOR3() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserVECTOR3, 0)
}

func (s *Type_Context) QUATERNION() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserQUATERNION, 0)
}

func (s *Type_Context) LIST() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLIST, 0)
}

func (s *Type_Context) MAP() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserMAP, 0)
}

func (s *Type_Context) LOC_STRING() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLOC_STRING, 0)
}

func (s *Type_Context) ENTITY() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserENTITY, 0)
}

func (s *Type_Context) TYPE() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserTYPE, 0)
}

func (s *Type_Context) LESS() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserLESS, 0)
}

func (s *Type_Context) AllDomainType() []IDomainTypeContext {
	var ts = s.GetTypedRuleContexts(reflect.TypeOf((*IDomainTypeContext)(nil)).Elem())
	var tst = make([]IDomainTypeContext, len(ts))

	for i, t := range ts {
		if t != nil {
			tst[i] = t.(IDomainTypeContext)
		}
	}

	return tst
}

func (s *Type_Context) DomainType(i int) IDomainTypeContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IDomainTypeContext)(nil)).Elem(), i)

	if t == nil {
		return nil
	}

	return t.(IDomainTypeContext)
}

func (s *Type_Context) GREATER() antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserGREATER, 0)
}

func (s *Type_Context) AllCOMMA() []antlr.TerminalNode {
	return s.GetTokens(FCGSpikeParserCOMMA)
}

func (s *Type_Context) COMMA(i int) antlr.TerminalNode {
	return s.GetToken(FCGSpikeParserCOMMA, i)
}

func (s *Type_Context) QualifiedIdent() IQualifiedIdentContext {
	var t = s.GetTypedRuleContext(reflect.TypeOf((*IQualifiedIdentContext)(nil)).Elem(), 0)

	if t == nil {
		return nil
	}

	return t.(IQualifiedIdentContext)
}

func (s *Type_Context) GetRuleContext() antlr.RuleContext {
	return s
}

func (s *Type_Context) ToStringTree(ruleNames []string, recog antlr.Recognizer) string {
	return antlr.TreesStringTree(s, ruleNames, recog)
}

func (s *Type_Context) EnterRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.EnterType_(s)
	}
}

func (s *Type_Context) ExitRule(listener antlr.ParseTreeListener) {
	if listenerT, ok := listener.(FCGSpikeParserListener); ok {
		listenerT.ExitType_(s)
	}
}

func (p *FCGSpikeParser) Type_() (localctx IType_Context) {
	this := p
	_ = this

	localctx = NewType_Context(p, p.GetParserRuleContext(), p.GetState())
	p.EnterRule(localctx, 34, FCGSpikeParserRULE_type_)
	var _la int

	defer func() {
		p.ExitRule()
	}()

	defer func() {
		if err := recover(); err != nil {
			if v, ok := err.(antlr.RecognitionException); ok {
				localctx.SetException(v)
				p.GetErrorHandler().ReportError(p, v)
				p.GetErrorHandler().Recover(p, v)
			} else {
				panic(err)
			}
		}
	}()

	p.SetState(276)
	p.GetErrorHandler().Sync(p)
	switch p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 23, p.GetParserRuleContext()) {
	case 1:
		p.EnterOuterAlt(localctx, 1)
		{
			p.SetState(248)
			_la = p.GetTokenStream().LA(1)

			if !(((_la-42)&-(0x1f+1)) == 0 && ((1<<uint((_la-42)))&((1<<(FCGSpikeParserOBJECT-42))|(1<<(FCGSpikeParserTYPE-42))|(1<<(FCGSpikeParserBOOL-42))|(1<<(FCGSpikeParserINT-42))|(1<<(FCGSpikeParserINT64-42))|(1<<(FCGSpikeParserFLOAT-42))|(1<<(FCGSpikeParserSTRING-42))|(1<<(FCGSpikeParserCOLOR-42))|(1<<(FCGSpikeParserVECTOR2-42))|(1<<(FCGSpikeParserVECTOR3-42))|(1<<(FCGSpikeParserQUATERNION-42))|(1<<(FCGSpikeParserLIST-42))|(1<<(FCGSpikeParserMAP-42))|(1<<(FCGSpikeParserLOC_STRING-42))|(1<<(FCGSpikeParserENTITY-42)))) != 0) {
				p.GetErrorHandler().RecoverInline(p)
			} else {
				p.GetErrorHandler().ReportMatch(p)
				p.Consume()
			}
		}
		p.SetState(260)
		p.GetErrorHandler().Sync(p)

		if p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 20, p.GetParserRuleContext()) == 1 {
			{
				p.SetState(249)
				p.Match(FCGSpikeParserLESS)
			}
			{
				p.SetState(250)
				p.DomainType()
			}
			p.SetState(255)
			p.GetErrorHandler().Sync(p)
			_la = p.GetTokenStream().LA(1)

			for _la == FCGSpikeParserCOMMA {
				{
					p.SetState(251)
					p.Match(FCGSpikeParserCOMMA)
				}
				{
					p.SetState(252)
					p.DomainType()
				}

				p.SetState(257)
				p.GetErrorHandler().Sync(p)
				_la = p.GetTokenStream().LA(1)
			}
			{
				p.SetState(258)
				p.Match(FCGSpikeParserGREATER)
			}

		}

	case 2:
		p.EnterOuterAlt(localctx, 2)
		{
			p.SetState(262)
			p.QualifiedIdent()
		}
		p.SetState(274)
		p.GetErrorHandler().Sync(p)

		if p.GetInterpreter().AdaptivePredict(p.GetTokenStream(), 22, p.GetParserRuleContext()) == 1 {
			{
				p.SetState(263)
				p.Match(FCGSpikeParserLESS)
			}
			{
				p.SetState(264)
				p.DomainType()
			}
			p.SetState(269)
			p.GetErrorHandler().Sync(p)
			_la = p.GetTokenStream().LA(1)

			for _la == FCGSpikeParserCOMMA {
				{
					p.SetState(265)
					p.Match(FCGSpikeParserCOMMA)
				}
				{
					p.SetState(266)
					p.DomainType()
				}

				p.SetState(271)
				p.GetErrorHandler().Sync(p)
				_la = p.GetTokenStream().LA(1)
			}
			{
				p.SetState(272)
				p.Match(FCGSpikeParserGREATER)
			}

		}

	}

	return localctx
}

func (p *FCGSpikeParser) Sempred(localctx antlr.RuleContext, ruleIndex, predIndex int) bool {
	switch ruleIndex {
	case 1:
		var t *ExpressionContext = nil
		if localctx != nil {
			t = localctx.(*ExpressionContext)
		}
		return p.Expression_Sempred(t, predIndex)

	default:
		panic("No predicate with index: " + fmt.Sprint(ruleIndex))
	}
}

func (p *FCGSpikeParser) Expression_Sempred(localctx antlr.RuleContext, predIndex int) bool {
	this := p
	_ = this

	switch predIndex {
	case 0:
		return p.Precpred(p.GetParserRuleContext(), 9)

	case 1:
		return p.Precpred(p.GetParserRuleContext(), 8)

	case 2:
		return p.Precpred(p.GetParserRuleContext(), 7)

	case 3:
		return p.Precpred(p.GetParserRuleContext(), 6)

	case 4:
		return p.Precpred(p.GetParserRuleContext(), 5)

	case 5:
		return p.Precpred(p.GetParserRuleContext(), 4)

	case 6:
		return p.Precpred(p.GetParserRuleContext(), 3)

	case 7:
		return p.Precpred(p.GetParserRuleContext(), 2)

	case 8:
		return p.Precpred(p.GetParserRuleContext(), 1)

	case 9:
		return p.Precpred(p.GetParserRuleContext(), 14)

	case 10:
		return p.Precpred(p.GetParserRuleContext(), 13)

	case 11:
		return p.Precpred(p.GetParserRuleContext(), 12)

	case 12:
		return p.Precpred(p.GetParserRuleContext(), 11)

	case 13:
		return p.Precpred(p.GetParserRuleContext(), 10)

	default:
		panic("No predicate with index: " + fmt.Sprint(predIndex))
	}
}
