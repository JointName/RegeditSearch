package main

// window title in each language
var titleTrans = map[string]string{
	"zh-Hant": "登錄檔搜尋與刪除工具",
	"en":      "Registry Search & Delete Tool",
	"ja":      "レジストリ検索・削除ツール",
	"ko":      "레지스트리 검색 및 삭제 도구",
	"fr":      "Recherche et suppression dans le registre",
	"ru":      "Поиск и удаление в реестре",
	"de":      "Registrierung suchen und löschen",
}

func init() {
	for code, v := range titleTrans {
		if m := dicts[code]; m != nil {
			m[appTitle] = v
		}
	}
}
