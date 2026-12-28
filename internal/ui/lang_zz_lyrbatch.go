package ui

// Buscar las letras que faltan (lyricsbatch.go), en los veintiún idiomas.
func init() {
	for lang, v := range map[string][4]string{
		// set_lyr_batch, lyr_batch_sub, lyr_batch_stop, lyr_batch_done
		"es":    {"Buscar letras que faltan", "De toda la biblioteca, poco a poco", "Buscando: %d %% · A para parar", "%d letras nuevas"},
		"en":    {"Find missing lyrics", "For the whole library, a little at a time", "Searching: %d %% · A to stop", "%d new lyrics"},
		"pt":    {"Buscar letras que faltam", "De toda a biblioteca, aos poucos", "Buscando: %d %% · A para parar", "%d letras novas"},
		"fr":    {"Chercher les paroles manquantes", "Pour toute la bibliothèque, peu à peu", "Recherche : %d %% · A pour arrêter", "%d nouvelles paroles"},
		"it":    {"Cerca i testi mancanti", "Per tutta la libreria, un po' alla volta", "Ricerca: %d %% · A per fermare", "%d nuovi testi"},
		"de":    {"Fehlende Songtexte suchen", "Für die ganze Bibliothek, nach und nach", "Suche: %d %% · A zum Stoppen", "%d neue Songtexte"},
		"nl":    {"Ontbrekende songteksten zoeken", "Voor de hele bibliotheek, beetje bij beetje", "Zoeken: %d %% · A om te stoppen", "%d nieuwe songteksten"},
		"sv":    {"Hitta saknade låttexter", "För hela biblioteket, lite i taget", "Söker: %d %% · A för att stoppa", "%d nya låttexter"},
		"pl":    {"Znajdź brakujące teksty", "Dla całej biblioteki, po trochu", "Szukam: %d %% · A, aby zatrzymać", "Nowe teksty: %d"},
		"tr":    {"Eksik şarkı sözlerini bul", "Tüm kitaplık için, azar azar", "Aranıyor: %%%d · durdurmak için A", "%d yeni şarkı sözü"},
		"ru":    {"Найти недостающие тексты", "Для всей библиотеки, понемногу", "Поиск: %d %% · A — остановить", "Новых текстов: %d"},
		"uk":    {"Знайти відсутні тексти", "Для всієї бібліотеки, потроху", "Пошук: %d %% · A — зупинити", "Нових текстів: %d"},
		"id":    {"Cari lirik yang belum ada", "Untuk seluruh pustaka, sedikit demi sedikit", "Mencari: %d %% · A untuk berhenti", "%d lirik baru"},
		"vi":    {"Tìm lời bài hát còn thiếu", "Cho cả thư viện, từng chút một", "Đang tìm: %d %% · A để dừng", "%d lời bài hát mới"},
		"ja":    {"足りない歌詞を探す", "ライブラリ全体を少しずつ", "検索中: %d %% · Aで停止", "新しい歌詞: %d"},
		"zh":    {"查找缺少的歌词", "整个音乐库，慢慢来", "正在查找：%d %% · 按 A 停止", "新歌词：%d"},
		"zh-TW": {"尋找缺少的歌詞", "整個音樂庫，慢慢來", "正在尋找：%d %% · 按 A 停止", "新歌詞：%d"},
		"ko":    {"없는 가사 찾기", "라이브러리 전체를 조금씩", "찾는 중: %d %% · A로 중지", "새 가사 %d개"},
		"th":    {"หาเนื้อเพลงที่ขาด", "ทั้งคลังเพลง ทีละนิด", "กำลังหา: %d %% · กด A เพื่อหยุด", "เนื้อเพลงใหม่ %d เพลง"},
		"hi":    {"छूटे बोल खोजें", "पूरी लाइब्रेरी के लिए, धीरे-धीरे", "खोज रहे हैं: %d %% · रोकने के लिए A", "%d नए बोल"},
		"ar":    {"البحث عن الكلمات الناقصة", "للمكتبة كلها، شيئًا فشيئًا", "جارٍ البحث: %d %% · A للإيقاف", "%d كلمات جديدة"},
	} {
		if strs[lang] != nil {
			strs[lang]["set_lyr_batch"], strs[lang]["lyr_batch_sub"], strs[lang]["lyr_batch_stop"], strs[lang]["lyr_batch_done"] = v[0], v[1], v[2], v[3]
		}
	}
}
