package main

// i18n_dict_f.go covers the strings added after the first public release: the CSV "actual store" column
// and the offline hive warning shown when .LOG1/.LOG2 files sit next to the hive.
// Merged into dicts at init time, existing keys win.

var fillExtraF = map[string]map[string]string{
	"en": {
		"实际存储": "Actual store",
		"离线注册表带有未回放的日志": "Offline hive has unreplayed logs",
		"这个 hive 旁边还有日志文件：%s\n\n说明它没有被原系统正常卸载。原系统下次加载时会回放这些日志，在这里做的修改可能被回滚，或让 hive 变得不一致。\n\n建议先复制一份这个 hive 再动手，或者回到原系统正常关机后再操作。\n\n仍然继续加载吗？": "This hive still has log files next to it: %s\n\nThat means it was not unmounted cleanly by the original system. When that system loads the hive again it replays these logs, so edits made here may be rolled back or leave the hive inconsistent.\n\nCopy the hive first, or shut the original system down properly and work on it after that.\n\nLoad it anyway?",
	},
	"zh-Hant": {
		"实际存储": "實際儲存",
		"离线注册表带有未回放的日志": "離線登錄檔帶有未回放的日誌",
		"这个 hive 旁边还有日志文件：%s\n\n说明它没有被原系统正常卸载。原系统下次加载时会回放这些日志，在这里做的修改可能被回滚，或让 hive 变得不一致。\n\n建议先复制一份这个 hive 再动手，或者回到原系统正常关机后再操作。\n\n仍然继续加载吗？": "這個 hive 旁邊還有日誌檔：%s\n\n代表它沒有被原系統正常卸載。原系統下次載入時會回放這些日誌，在這裡做的修改可能被回滾，或讓 hive 變得不一致。\n\n建議先複製一份這個 hive 再動手，或者回到原系統正常關機後再操作。\n\n仍然繼續載入嗎？",
	},
	"ja": {
		"实际存储": "実際の保存先",
		"离线注册表带有未回放的日志": "オフライン ハイブに未反映のログがあります",
		"这个 hive 旁边还有日志文件：%s\n\n说明它没有被原系统正常卸载。原系统下次加载时会回放这些日志，在这里做的修改可能被回滚，或让 hive 变得不一致。\n\n建议先复制一份这个 hive 再动手，或者回到原系统正常关机后再操作。\n\n仍然继续加载吗？": "この hive の隣にログ ファイルが残っています：%s\n\n元のシステムで正常にアンマウントされていないことを意味します。元のシステムが次にこの hive を読み込むときにログを再生するため、ここでの変更は巻き戻されたり、hive が不整合になったりする可能性があります。\n\n先にこの hive をコピーしてから作業するか、元のシステムを正常にシャットダウンしてから操作してください。\n\nそれでも読み込みますか？",
	},
	"ko": {
		"实际存储": "실제 저장 위치",
		"离线注册表带有未回放的日志": "오프라인 하이브에 반영되지 않은 로그가 있습니다",
		"这个 hive 旁边还有日志文件：%s\n\n说明它没有被原系统正常卸载。原系统下次加载时会回放这些日志，在这里做的修改可能被回滚，或让 hive 变得不一致。\n\n建议先复制一份这个 hive 再动手，或者回到原系统正常关机后再操作。\n\n仍然继续加载吗？": "이 hive 옆에 로그 파일이 남아 있습니다: %s\n\n원래 시스템에서 정상적으로 분리되지 않았다는 뜻입니다. 원래 시스템이 다음에 이 hive를 로드할 때 이 로그를 재생하므로, 여기서 한 변경이 되돌려지거나 hive가 일관성 없는 상태가 될 수 있습니다.\n\n먼저 이 hive를 복사한 뒤 작업하거나, 원래 시스템을 정상 종료한 뒤에 작업하세요.\n\n그래도 계속 로드할까요?",
	},
	"fr": {
		"实际存储": "Stockage réel",
		"离线注册表带有未回放的日志": "La ruche hors ligne contient des journaux non rejoués",
		"这个 hive 旁边还有日志文件：%s\n\n说明它没有被原系统正常卸载。原系统下次加载时会回放这些日志，在这里做的修改可能被回滚，或让 hive 变得不一致。\n\n建议先复制一份这个 hive 再动手，或者回到原系统正常关机后再操作。\n\n仍然继续加载吗？": "Des fichiers journaux accompagnent encore cette ruche : %s\n\nCela signifie qu'elle n'a pas été démontée proprement par le système d'origine. Lors de son prochain chargement, ce système rejouera ces journaux : les modifications faites ici peuvent donc être annulées ou rendre la ruche incohérente.\n\nCopiez d'abord la ruche, ou arrêtez proprement le système d'origine avant d'intervenir.\n\nLa charger quand même ?",
	},
	"ru": {
		"实际存储": "Фактическое хранилище",
		"离线注册表带有未回放的日志": "У автономного куста есть невоспроизведённые журналы",
		"这个 hive 旁边还有日志文件：%s\n\n说明它没有被原系统正常卸载。原系统下次加载时会回放这些日志，在这里做的修改可能被回滚，或让 hive 变得不一致。\n\n建议先复制一份这个 hive 再动手，或者回到原系统正常关机后再操作。\n\n仍然继续加载吗？": "Рядом с этим кустом остались файлы журналов: %s\n\nЭто значит, что исходная система не отключила его корректно. При следующей загрузке она воспроизведёт эти журналы, поэтому изменения, сделанные здесь, могут быть отменены или сделают куст несогласованным.\n\nСначала скопируйте куст либо корректно завершите работу исходной системы и работайте после этого.\n\nВсё равно загрузить?",
	},
	"de": {
		"实际存储": "Tatsächlicher Speicherort",
		"离线注册表带有未回放的日志": "Offline-Hive hat nicht abgespielte Protokolle",
		"这个 hive 旁边还有日志文件：%s\n\n说明它没有被原系统正常卸载。原系统下次加载时会回放这些日志，在这里做的修改可能被回滚，或让 hive 变得不一致。\n\n建议先复制一份这个 hive 再动手，或者回到原系统正常关机后再操作。\n\n仍然继续加载吗？": "Neben diesem Hive liegen noch Protokolldateien: %s\n\nDas bedeutet, dass das ursprüngliche System ihn nicht sauber ausgehängt hat. Beim nächsten Laden spielt dieses System die Protokolle wieder ab, daher können hier vorgenommene Änderungen zurückgerollt werden oder den Hive inkonsistent machen.\n\nKopieren Sie den Hive zuerst, oder fahren Sie das ursprüngliche System ordnungsgemäß herunter und arbeiten Sie danach.\n\nTrotzdem laden?",
	},
}

func init() {
	for lg, m := range fillExtraF {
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
