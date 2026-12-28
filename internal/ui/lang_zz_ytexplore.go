package ui

// La pantalla de YouTube Music (ytexplore.go), en los veintiún idiomas.
func init() {
	for lang, v := range map[string][7]string{
		// yx_new, yx_charts, yx_moods, yx_recent, yx_no_recent, yx_g_x, yx_loading
		"es":    {"Novedades", "Éxitos", "Géneros", "Recientes", "Aquí sale lo que abras", "Cargar de nuevo", "Cargando..."},
		"en":    {"New releases", "Charts", "Genres", "Recent", "What you open shows up here", "Load again", "Loading..."},
		"pt":    {"Novidades", "Paradas", "Gêneros", "Recentes", "O que você abrir aparece aqui", "Carregar de novo", "Carregando..."},
		"fr":    {"Nouveautés", "Classements", "Genres", "Récents", "Ce que vous ouvrez s'affiche ici", "Recharger", "Chargement..."},
		"it":    {"Novità", "Classifiche", "Generi", "Recenti", "Quello che apri compare qui", "Ricarica", "Caricamento..."},
		"de":    {"Neuheiten", "Charts", "Genres", "Zuletzt", "Was du öffnest, steht hier", "Neu laden", "Wird geladen..."},
		"nl":    {"Nieuw", "Hitlijsten", "Genres", "Recent", "Wat je opent, staat hier", "Opnieuw laden", "Laden..."},
		"sv":    {"Nytt", "Topplistor", "Genrer", "Senaste", "Det du öppnar hamnar här", "Ladda igen", "Laddar..."},
		"pl":    {"Nowości", "Listy przebojów", "Gatunki", "Ostatnie", "Tu pojawi się to, co otworzysz", "Wczytaj ponownie", "Wczytywanie..."},
		"tr":    {"Yeni çıkanlar", "Listeler", "Türler", "Son açılanlar", "Açtıkların burada görünür", "Yeniden yükle", "Yükleniyor..."},
		"ru":    {"Новинки", "Чарты", "Жанры", "Недавние", "Здесь будет то, что вы откроете", "Загрузить снова", "Загрузка..."},
		"uk":    {"Новинки", "Чарти", "Жанри", "Нещодавні", "Тут з'явиться те, що ви відкриєте", "Завантажити знову", "Завантаження..."},
		"id":    {"Rilisan baru", "Tangga lagu", "Genre", "Terbaru", "Yang kamu buka muncul di sini", "Muat ulang", "Memuat..."},
		"vi":    {"Mới phát hành", "Bảng xếp hạng", "Thể loại", "Gần đây", "Những gì bạn mở sẽ hiện ở đây", "Tải lại", "Đang tải..."},
		"ja":    {"新作", "チャート", "ジャンル", "最近", "開いたものがここに出ます", "再読み込み", "読み込み中..."},
		"zh":    {"新发行", "排行榜", "流派", "最近", "打开过的会出现在这里", "重新加载", "正在加载..."},
		"zh-TW": {"新發行", "排行榜", "曲風", "最近", "開過的會出現在這裡", "重新載入", "載入中..."},
		"ko":    {"최신 음악", "차트", "장르", "최근", "연 항목이 여기에 표시됩니다", "다시 불러오기", "불러오는 중..."},
		"th":    {"มาใหม่", "ชาร์ต", "แนวเพลง", "ล่าสุด", "สิ่งที่เปิดจะขึ้นที่นี่", "โหลดอีกครั้ง", "กำลังโหลด..."},
		"hi":    {"नई रिलीज़", "चार्ट", "शैलियाँ", "हाल के", "जो खोलेंगे वह यहाँ दिखेगा", "फिर से लोड करें", "लोड हो रहा है..."},
		"ar":    {"الإصدارات الجديدة", "الأكثر رواجًا", "الأنواع", "الأخيرة", "ما تفتحه يظهر هنا", "التحميل مجددًا", "جارٍ التحميل..."},
	} {
		if strs[lang] != nil {
			for i, k := range []string{"yx_new", "yx_charts", "yx_moods", "yx_recent", "yx_no_recent", "yx_g_x", "yx_loading"} {
				strs[lang][k] = v[i]
			}
			strs[lang]["scr_ytm"] = "YouTube Music"
		}
	}
}
