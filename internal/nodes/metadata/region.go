package metadata

import (
	"strings"
	"unicode"
)

type Region struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

var regions = []struct {
	Region
	Terms []string
}{
	{Region{"HK", "香港"}, []string{"🇭🇰", "香港", "hong kong", "hongkong"}},
	{Region{"JP", "日本"}, []string{"🇯🇵", "日本", "东京", "東京", "大阪", "japan", "tokyo", "osaka"}},
	{Region{"US", "美国"}, []string{"🇺🇸", "美国", "洛杉矶", "西雅图", "硅谷", "united states", "los angeles", "seattle", "san jose"}},
	{Region{"SG", "新加坡"}, []string{"🇸🇬", "新加坡", "singapore"}},
	{Region{"TW", "台湾"}, []string{"🇹🇼", "台湾", "台灣", "台北", "taiwan", "taipei"}},
	{Region{"KR", "韩国"}, []string{"🇰🇷", "韩国", "韓國", "首尔", "首爾", "korea", "seoul"}},
	{Region{"GB", "英国"}, []string{"🇬🇧", "英国", "英國", "伦敦", "倫敦", "united kingdom", "london"}},
	{Region{"DE", "德国"}, []string{"🇩🇪", "德国", "德國", "法兰克福", "法蘭克福", "germany", "frankfurt"}},
	{Region{"FR", "法国"}, []string{"🇫🇷", "法国", "法國", "巴黎", "france", "paris"}},
	{Region{"CA", "加拿大"}, []string{"🇨🇦", "加拿大", "canada", "toronto", "vancouver"}},
	{Region{"AU", "澳大利亚"}, []string{"🇦🇺", "澳大利亚", "澳洲", "australia", "sydney"}},
	{Region{"NL", "荷兰"}, []string{"🇳🇱", "荷兰", "荷蘭", "netherlands", "amsterdam"}},
	{Region{"RU", "俄罗斯"}, []string{"🇷🇺", "俄罗斯", "俄羅斯", "russia", "moscow"}},
	{Region{"IN", "印度"}, []string{"🇮🇳", "印度", "india", "mumbai"}},
	{Region{"AR", "阿根廷"}, []string{"🇦🇷", "阿根廷", "argentina", "buenos aires"}},
	{Region{"TR", "土耳其"}, []string{"🇹🇷", "土耳其", "turkey", "türkiye", "turkiye", "istanbul"}},
}

func Infer(name string) Region {
	value := strings.ToLower(name)
	for _, candidate := range regions {
		for _, term := range candidate.Terms {
			if strings.Contains(value, strings.ToLower(term)) {
				return candidate.Region
			}
		}
	}
	// Recognize standalone ISO codes in common custom-node names such as JP 01,
	// HK-01 and US_1, while avoiding partial matches inside words (e.g. IN).
	for _, token := range strings.FieldsFunc(strings.ToUpper(name), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	}) {
		if len(token) != 2 {
			continue
		}
		for _, candidate := range regions {
			if token == candidate.Code {
				return candidate.Region
			}
		}
	}
	return Region{Code: "OTHER", Name: "其他"}
}
