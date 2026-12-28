package ui

// El nombre de la baldosa de Ajustes que apaga los gestos de los gatillos en
// el sleep (#23), en los veintiún idiomas.
func init() {
	for lang, v := range map[string]string{
		"es":    "Gestos del sleep",
		"en":    "Sleep gestures",
		"pt":    "Gestos no sleep",
		"fr":    "Gestes en veille",
		"it":    "Gesti in sleep",
		"de":    "Sleep-Gesten",
		"nl":    "Slaapgebaren",
		"sv":    "Vilogester",
		"pl":    "Gesty uśpienia",
		"tr":    "Uyku hareketleri",
		"ru":    "Жесты во сне",
		"uk":    "Жести у сні",
		"id":    "Gestur tidur",
		"vi":    "Cử chỉ khi ngủ",
		"ja":    "スリープ中の操作",
		"zh":    "休眠手势",
		"zh-TW": "休眠手勢",
		"ko":    "슬립 제스처",
		"th":    "ท่าทางตอนพักเครื่อง",
		"hi":    "स्लीप जेस्चर",
		"ar":    "إيماءات السكون",
	} {
		if strs[lang] != nil {
			strs[lang]["set_gestures"] = v
		}
	}
}
