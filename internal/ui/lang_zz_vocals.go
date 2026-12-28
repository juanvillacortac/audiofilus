package ui

// Quitar la voz (karaoke, engine/vocals.go) en Ajustes → Sonido, en los
// veintiún idiomas.
func init() {
	for lang, v := range map[string][3]string{
		// set_vocals, voc_light, voc_full
		"es":    {"Quitar la voz", "A medias", "Toda"},
		"en":    {"Remove vocals", "Partly", "Fully"},
		"pt":    {"Remover a voz", "Em parte", "Toda"},
		"fr":    {"Retirer la voix", "En partie", "Entièrement"},
		"it":    {"Togli la voce", "In parte", "Tutta"},
		"de":    {"Gesang entfernen", "Teilweise", "Ganz"},
		"nl":    {"Zang weghalen", "Deels", "Helemaal"},
		"sv":    {"Ta bort sång", "Delvis", "Helt"},
		"pl":    {"Usuń wokal", "Częściowo", "Całkiem"},
		"tr":    {"Vokali kaldır", "Kısmen", "Tamamen"},
		"ru":    {"Убрать голос", "Частично", "Полностью"},
		"uk":    {"Прибрати голос", "Частково", "Повністю"},
		"id":    {"Hapus vokal", "Sebagian", "Penuh"},
		"vi":    {"Bỏ giọng hát", "Một phần", "Hoàn toàn"},
		"ja":    {"ボーカル除去", "弱", "強"},
		"zh":    {"去除人声", "部分", "全部"},
		"zh-TW": {"去除人聲", "部分", "全部"},
		"ko":    {"보컬 제거", "약하게", "완전히"},
		"th":    {"ตัดเสียงร้อง", "บางส่วน", "ทั้งหมด"},
		"hi":    {"आवाज़ हटाएँ", "कुछ", "पूरी"},
		"ar":    {"إزالة الصوت", "جزئيًا", "كليًا"},
	} {
		if strs[lang] != nil {
			strs[lang]["set_vocals"], strs[lang]["voc_light"], strs[lang]["voc_full"] = v[0], v[1], v[2]
		}
	}
}
