package ui

// Los textos de los álbumes y las listas de YouTube Music en Buscar
// (ytmusic.go), en los veintiún idiomas.
func init() {
	for lang, v := range map[string][3]string{
		// ytm_album, ytm_download_all, ytm_playlist
		"es":    {"Álbum", "Descargar todo", "Lista"},
		"en":    {"Album", "Download all", "Playlist"},
		"pt":    {"Álbum", "Baixar tudo", "Playlist"},
		"fr":    {"Album", "Tout télécharger", "Playlist"},
		"it":    {"Album", "Scarica tutto", "Playlist"},
		"de":    {"Album", "Alle herunterladen", "Playlist"},
		"nl":    {"Album", "Alles downloaden", "Afspeellijst"},
		"sv":    {"Album", "Ladda ner alla", "Spellista"},
		"pl":    {"Album", "Pobierz wszystko", "Playlista"},
		"tr":    {"Albüm", "Tümünü indir", "Çalma listesi"},
		"ru":    {"Альбом", "Скачать всё", "Плейлист"},
		"uk":    {"Альбом", "Завантажити все", "Плейлист"},
		"id":    {"Album", "Unduh semua", "Playlist"},
		"vi":    {"Album", "Tải tất cả", "Danh sách phát"},
		"ja":    {"アルバム", "すべてダウンロード", "プレイリスト"},
		"zh":    {"专辑", "全部下载", "歌单"},
		"zh-TW": {"專輯", "全部下載", "播放清單"},
		"ko":    {"앨범", "모두 다운로드", "플레이리스트"},
		"th":    {"อัลบั้ม", "ดาวน์โหลดทั้งหมด", "เพลย์ลิสต์"},
		"hi":    {"एल्बम", "सब डाउनलोड करें", "प्लेलिस्ट"},
		"ar":    {"ألبوم", "تنزيل الكل", "قائمة تشغيل"},
	} {
		if strs[lang] != nil {
			strs[lang]["ytm_album"], strs[lang]["ytm_download_all"], strs[lang]["ytm_playlist"] = v[0], v[1], v[2]
		}
	}
}
