package main

// i18n_dict_e.go covers the remaining texts that reach the UI through msgBox or the security-product hint:
// the two "search precondition" errors returned by readConfig, and the four product labels shown when
// a self-protection driver blocks a delete. Merged into dicts at init time, existing keys win.

var fillExtraE = map[string]map[string]string{
	"en": {
		"请至少勾选一个搜索目标（键名 / 值名称 / 值数据）。": "Select at least one search target (key name / value name / value data).",
		"请先点「加载离线注册表」挂载一个配置单元文件。":      "Click Load offline hive first to mount a hive file.",
		"360 主动防御（ZhuDongFangYu）":      "360 Active Defense (ZhuDongFangYu)",
		"360 安全卫士（360tray）":            "360 Total Security (360tray)",
		"360 杀毒（360sd）":                "360 Antivirus (360sd)",
		"360 安全卫士（360Safe）":            "360 Total Security (360Safe)",
	},
	"zh-Hant": {
		"请至少勾选一个搜索目标（键名 / 值名称 / 值数据）。": "請至少勾選一個搜尋目標（鍵名 / 值名稱 / 值資料）。",
		"请先点「加载离线注册表」挂载一个配置单元文件。":      "請先點「載入離線登錄檔」掛載一個設定單元檔案。",
		"360 主动防御（ZhuDongFangYu）":      "360 主動防禦（ZhuDongFangYu）",
		"360 安全卫士（360tray）":            "360 安全衛士（360tray）",
		"360 杀毒（360sd）":                "360 防毒（360sd）",
		"360 安全卫士（360Safe）":            "360 安全衛士（360Safe）",
	},
	"ja": {
		"请至少勾选一个搜索目标（键名 / 值名称 / 值数据）。": "検索対象を少なくとも 1 つ選択してください（キー名 / 値の名前 / 値のデータ）。",
		"请先点「加载离线注册表」挂载一个配置单元文件。":      "先に「オフライン ハイブ」をクリックしてハイブ ファイルをマウントしてください。",
		"360 主动防御（ZhuDongFangYu）":      "360 アクティブ防御（ZhuDongFangYu）",
		"360 安全卫士（360tray）":            "360 セキュリティ（360tray）",
		"360 杀毒（360sd）":                "360 アンチウイルス（360sd）",
		"360 安全卫士（360Safe）":            "360 セキュリティ（360Safe）",
	},
	"ko": {
		"请至少勾选一个搜索目标（键名 / 值名称 / 值数据）。": "검색 대상(키 이름 / 값 이름 / 값 데이터)을 하나 이상 선택하세요.",
		"请先点「加载离线注册表」挂载一个配置单元文件。":      "먼저 '오프라인 하이브'를 눌러 하이브 파일을 마운트하세요.",
		"360 主动防御（ZhuDongFangYu）":      "360 능동 방어(ZhuDongFangYu)",
		"360 安全卫士（360tray）":            "360 토털 시큐리티(360tray)",
		"360 杀毒（360sd）":                "360 안티바이러스(360sd)",
		"360 安全卫士（360Safe）":            "360 토털 시큐리티(360Safe)",
	},
	"fr": {
		"请至少勾选一个搜索目标（键名 / 值名称 / 值数据）。": "Sélectionnez au moins une cible de recherche (nom de clé / nom de valeur / données de valeur).",
		"请先点「加载离线注册表」挂载一个配置单元文件。":      "Cliquez d'abord sur « Charger ruche » pour monter un fichier hive.",
		"360 主动防御（ZhuDongFangYu）":      "360 Défense active (ZhuDongFangYu)",
		"360 安全卫士（360tray）":            "360 Total Security (360tray)",
		"360 杀毒（360sd）":                "360 Antivirus (360sd)",
		"360 安全卫士（360Safe）":            "360 Total Security (360Safe)",
	},
	"ru": {
		"请至少勾选一个搜索目标（键名 / 值名称 / 值数据）。": "Выберите хотя бы одну цель поиска (имя раздела / имя параметра / данные параметра).",
		"请先点「加载离线注册表」挂载一个配置单元文件。":      "Сначала нажмите «Загрузить куст», чтобы подключить файл куста.",
		"360 主动防御（ZhuDongFangYu）":      "360 Активная защита (ZhuDongFangYu)",
		"360 安全卫士（360tray）":            "360 Total Security (360tray)",
		"360 杀毒（360sd）":                "360 Антивирус (360sd)",
		"360 安全卫士（360Safe）":            "360 Total Security (360Safe)",
	},
	"de": {
		"请至少勾选一个搜索目标（键名 / 值名称 / 值数据）。": "Wählen Sie mindestens ein Suchziel (Schlüsselname / Wertname / Wertdaten).",
		"请先点「加载离线注册表」挂载一个配置单元文件。":      "Klicken Sie zuerst auf „Hive laden“, um eine Hive-Datei einzubinden.",
		"360 主动防御（ZhuDongFangYu）":      "360 Aktive Verteidigung (ZhuDongFangYu)",
		"360 安全卫士（360tray）":            "360 Total Security (360tray)",
		"360 杀毒（360sd）":                "360 Antivirus (360sd)",
		"360 安全卫士（360Safe）":            "360 Total Security (360Safe)",
	},
}

func init() {
	for lg, m := range fillExtraE {
		if dicts[lg] == nil {
			dicts[lg] = map[string]string{}
		}
		for k, v := range m {
			if _, ok := dicts[lg][k]; !ok {
				dicts[lg][k] = v
			}
		}
	}
}
