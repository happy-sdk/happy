// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package slug

// foldCompat holds characters whose NFKC decomposition is plain ASCII
// letters or digits, plus the Latin turned e (ǝ), which folds like its
// neighbours Ə and ə. They are listed explicitly because pkg/ takes no
// dependency on Unicode normalization tables: the angstrom sign U+212B (a),
// Ǣ ǣ Ǽ ǽ (ae) and Ǿ ǿ (o), whose precomposed forms the diacritic table
// misses, Roman numeral characters U+2160–U+217F ("Ⅷ" -> "viii"), superscript and subscript
// digits, circled digits (⓪ ①–⑳, with ⑩–⑳ giving two digits), circled
// Latin letters, and the feminine and masculine ordinal indicators.
var foldCompat = map[rune]string{
	'ǝ': "e", 'ª': "a", 'º': "o",
	'\u212b': "a",
	'Ǣ':      "ae", 'ǣ': "ae", 'Ǽ': "ae", 'ǽ': "ae",
	'Ǿ': "o", 'ǿ': "o",
	'Ⅰ': "i", 'Ⅱ': "ii", 'Ⅲ': "iii", 'Ⅳ': "iv", 'Ⅴ': "v", 'Ⅵ': "vi", 'Ⅶ': "vii", 'Ⅷ': "viii", 'Ⅸ': "ix", 'Ⅹ': "x", 'Ⅺ': "xi", 'Ⅻ': "xii", 'Ⅼ': "l", 'Ⅽ': "c", 'Ⅾ': "d", 'Ⅿ': "m",
	'ⅰ': "i", 'ⅱ': "ii", 'ⅲ': "iii", 'ⅳ': "iv", 'ⅴ': "v", 'ⅵ': "vi", 'ⅶ': "vii", 'ⅷ': "viii", 'ⅸ': "ix", 'ⅹ': "x", 'ⅺ': "xi", 'ⅻ': "xii", 'ⅼ': "l", 'ⅽ': "c", 'ⅾ': "d", 'ⅿ': "m",
	'⁰': "0", '₀': "0",
	'¹': "1", '₁': "1",
	'²': "2", '₂': "2",
	'³': "3", '₃': "3",
	'⁴': "4", '₄': "4",
	'⁵': "5", '₅': "5",
	'⁶': "6", '₆': "6",
	'⁷': "7", '₇': "7",
	'⁸': "8", '₈': "8",
	'⁹': "9", '₉': "9",
	'⓪': "0",
	'①': "1",
	'②': "2",
	'③': "3",
	'④': "4",
	'⑤': "5",
	'⑥': "6",
	'⑦': "7",
	'⑧': "8",
	'⑨': "9",
	'⑩': "10",
	'⑪': "11",
	'⑫': "12",
	'⑬': "13",
	'⑭': "14",
	'⑮': "15",
	'⑯': "16",
	'⑰': "17",
	'⑱': "18",
	'⑲': "19",
	'⑳': "20",
	'Ⓐ': "a", 'ⓐ': "a",
	'Ⓑ': "b", 'ⓑ': "b",
	'Ⓒ': "c", 'ⓒ': "c",
	'Ⓓ': "d", 'ⓓ': "d",
	'Ⓔ': "e", 'ⓔ': "e",
	'Ⓕ': "f", 'ⓕ': "f",
	'Ⓖ': "g", 'ⓖ': "g",
	'Ⓗ': "h", 'ⓗ': "h",
	'Ⓘ': "i", 'ⓘ': "i",
	'Ⓙ': "j", 'ⓙ': "j",
	'Ⓚ': "k", 'ⓚ': "k",
	'Ⓛ': "l", 'ⓛ': "l",
	'Ⓜ': "m", 'ⓜ': "m",
	'Ⓝ': "n", 'ⓝ': "n",
	'Ⓞ': "o", 'ⓞ': "o",
	'Ⓟ': "p", 'ⓟ': "p",
	'Ⓠ': "q", 'ⓠ': "q",
	'Ⓡ': "r", 'ⓡ': "r",
	'Ⓢ': "s", 'ⓢ': "s",
	'Ⓣ': "t", 'ⓣ': "t",
	'Ⓤ': "u", 'ⓤ': "u",
	'Ⓥ': "v", 'ⓥ': "v",
	'Ⓦ': "w", 'ⓦ': "w",
	'Ⓧ': "x", 'ⓧ': "x",
	'Ⓨ': "y", 'ⓨ': "y",
	'Ⓩ': "z", 'ⓩ': "z",
}
