package ui

// Los órdenes de la biblioteca (sort.go), en los veintiún idiomas.
func init() {
	for lang, v := range map[string][8]string{
		// sort_by, sort_artist, sort_name, sort_title, sort_year, sort_added, sort_plays, sort_songs
		"es":    {"Ordenar por", "Artista", "Nombre", "Título", "Año", "Añadidos hace poco", "Más escuchados", "Más canciones"},
		"en":    {"Sort by", "Artist", "Name", "Title", "Year", "Recently added", "Most played", "Most songs"},
		"pt":    {"Ordenar por", "Artista", "Nome", "Título", "Ano", "Adicionados há pouco", "Mais ouvidos", "Mais músicas"},
		"fr":    {"Trier par", "Artiste", "Nom", "Titre", "Année", "Ajoutés récemment", "Les plus écoutés", "Le plus de titres"},
		"it":    {"Ordina per", "Artista", "Nome", "Titolo", "Anno", "Aggiunti di recente", "Più ascoltati", "Più brani"},
		"de":    {"Sortieren nach", "Interpret", "Name", "Titel", "Jahr", "Zuletzt hinzugefügt", "Meistgehört", "Meiste Titel"},
		"nl":    {"Sorteren op", "Artiest", "Naam", "Titel", "Jaar", "Recent toegevoegd", "Meest beluisterd", "Meeste nummers"},
		"sv":    {"Sortera efter", "Artist", "Namn", "Titel", "År", "Nyligen tillagda", "Mest spelade", "Flest låtar"},
		"pl":    {"Sortuj według", "Wykonawca", "Nazwa", "Tytuł", "Rok", "Ostatnio dodane", "Najczęściej słuchane", "Najwięcej utworów"},
		"tr":    {"Sırala", "Sanatçı", "Ad", "Başlık", "Yıl", "Son eklenenler", "En çok dinlenen", "En çok şarkı"},
		"ru":    {"Сортировка", "Исполнитель", "Имя", "Название", "Год", "Недавно добавленные", "Самые слушаемые", "Больше всего песен"},
		"uk":    {"Сортування", "Виконавець", "Ім'я", "Назва", "Рік", "Нещодавно додані", "Найчастіше слухані", "Найбільше пісень"},
		"id":    {"Urutkan", "Artis", "Nama", "Judul", "Tahun", "Baru ditambahkan", "Paling sering diputar", "Lagu terbanyak"},
		"vi":    {"Sắp xếp theo", "Nghệ sĩ", "Tên", "Tiêu đề", "Năm", "Mới thêm", "Nghe nhiều nhất", "Nhiều bài nhất"},
		"ja":    {"並べ替え", "アーティスト", "名前", "タイトル", "年", "最近追加", "よく聴く順", "曲数順"},
		"zh":    {"排序方式", "艺人", "名称", "标题", "年份", "最近添加", "最常播放", "歌曲最多"},
		"zh-TW": {"排序方式", "藝人", "名稱", "標題", "年份", "最近新增", "最常播放", "歌曲最多"},
		"ko":    {"정렬", "아티스트", "이름", "제목", "연도", "최근 추가", "많이 들은 순", "곡 많은 순"},
		"th":    {"เรียงตาม", "ศิลปิน", "ชื่อ", "ชื่อเพลง", "ปี", "เพิ่มล่าสุด", "ฟังบ่อยสุด", "เพลงมากสุด"},
		"hi":    {"इससे क्रमबद्ध करें", "कलाकार", "नाम", "शीर्षक", "वर्ष", "हाल में जोड़े गए", "सबसे ज़्यादा सुने", "सबसे ज़्यादा गाने"},
		"ar":    {"الترتيب حسب", "الفنان", "الاسم", "العنوان", "السنة", "المضافة حديثًا", "الأكثر استماعًا", "الأكثر أغانيَ"},
	} {
		if strs[lang] != nil {
			for i, k := range []string{"sort_by", "sort_artist", "sort_name", "sort_title", "sort_year", "sort_added", "sort_plays", "sort_songs"} {
				strs[lang][k] = v[i]
			}
		}
	}
}
