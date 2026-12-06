package stdpart

import (
	"fmt"
	"math/big"
)

// ParseInteger は、整数の文字列を数に読み替えます。
// 書けるのは、省略できる負号と数字だけです。
// 小数部、指数、桁区切り、正号、前後の空白、"007" のような先頭の 0 は
// 受け付けません。整数でない値は、近い整数に丸めずに誤りとして返します。
func ParseInteger(text string) (*big.Rat, error) {
	digits := text
	if len(digits) > 0 && digits[0] == '-' {
		digits = digits[1:]
	}
	if digits == "" {
		return nil, notInteger(text)
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return nil, notInteger(text)
		}
	}
	if len(digits) > 1 && digits[0] == '0' {
		return nil, notInteger(text)
	}
	// text は上の検査で数字と負号だけと確かめてあります。
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, notInteger(text)
	}
	return value, nil
}

func notInteger(text string) error {
	return fmt.Errorf("%q is not an integer; write digits with an optional minus sign, for example -3", text)
}
