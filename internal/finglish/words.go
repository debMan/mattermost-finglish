package finglish

// A small, intentionally transparent vocabulary. Add the opted-in user's
// common spellings here and add a regression test for ambiguous entries.
var words = map[string]string{
	"salam": "سلام", "salaam": "سلام", "dorood": "درود", "dorud": "درود",
	"khoobi": "خوبی", "khobi": "خوبی", "khubi": "خوبی", "khob": "خوب", "khoob": "خوب",
	"khoobam": "خوبم", "khobam": "خوبم", "khoobin": "خوبین", "khosh": "خوش",
	"mamnoon": "ممنون", "mamnon": "ممنون", "merci": "مرسی", "mersi": "مرسی",
	"tashakor": "تشکر", "tashakkor": "تشکر", "sepas": "سپاس", "lotfan": "لطفاً",
	"befarma": "بفرما", "befarmayid": "بفرمایید", "bebakhshid": "ببخشید", "bebakhsh": "ببخش",
	"chetori": "چطوری", "chetor": "چطور", "chekhabar": "چه خبر", "khabar": "خبر",
	"khodafez": "خداحافظ", "khodahafez": "خداحافظ", "felan": "فعلاً", "alan": "الان",
	"sobh": "صبح", "shab": "شب", "emrooz": "امروز", "emruz": "امروز", "farda": "فردا", "dirooz": "دیروز",
	"bale": "بله", "are": "آره", "na": "نه", "bashe": "باشه", "basho": "باشو",
	"man": "من", "to": "تو", "shoma": "شما", "ma": "ما", "oon": "اون", "in": "این",
	"ye": "یه", "yek": "یک", "chand": "چند", "hame": "همه", "hichi": "هیچی",
	"chi": "چی", "chera": "چرا", "koja": "کجا", "kodoom": "کدوم", "kodum": "کدوم",
	"ke": "که", "va": "و", "ya": "یا", "az": "از", "be": "به", "ba": "با", "baraye": "برای",
	"ro": "رو", "ra": "را", "ham": "هم", "hamin": "همین", "ta": "تا", "pas": "پس",
	"vali": "ولی", "ama": "اما", "chon": "چون", "agar": "اگر", "age": "اگه",
	"dar": "در", "daram": "دارم", "dari": "داری", "dare": "داره", "darim": "داریم",
	"nist": "نیست", "hast": "هست", "hastam": "هستم", "hasti": "هستی", "hastim": "هستیم",
	"nadarim": "نداریم", "nadaram": "ندارم", "nemidoonam": "نمی‌دونم", "nemidunam": "نمی‌دونم",
	"midoonam": "می‌دونم", "midunam": "می‌دونم", "mikham": "می‌خوام", "mikhay": "می‌خوای",
	"mishe": "می‌شه", "mishavad": "می‌شود", "mitooni": "می‌تونی", "mituni": "می‌تونی",
	"bia": "بیا", "boro": "برو", "bego": "بگو", "begoo": "بگو", "bebin": "ببین",
	"befrest": "بفرست", "ferestadam": "فرستادم", "resid": "رسید", "shod": "شد", "nashod": "نشد",
	"anjam": "انجام", "kar": "کار", "jalase": "جلسه", "yejalase": "یه جلسه", "saat": "ساعت",
	"dost": "دوست", "doost": "دوست", "hamegi": "همگی", "hamegon": "همگان", "khastan": "خواستن",
	"moshkel": "مشکل", "dorost": "درست", "chizi": "چیزی", "vaght": "وقت", "zood": "زود",
	"bishtar": "بیشتر", "kam": "کم", "ziad": "زیاد", "bad": "بعد", "ghabl": "قبل",
	"mobarake": "مبارکه", "aline": "عالیه", "aali": "عالی", "aliye": "عالیه",
}
