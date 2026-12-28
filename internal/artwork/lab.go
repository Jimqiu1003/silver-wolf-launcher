package artwork

import (
	"fmt"
	"strings"
)

// Original geometric illustrations. Keep the subject in the same visible
// area in both the wide hero and the centre crop of a portrait library card.
func labCover(id string, kind Kind, w, h int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img"><title>%s</title><rect width="100%%" height="100%%" fill="%s"/>`, w, h, w, h, glyph(id), tokenBaseBG)
	if kind == KindCard {
		b.WriteString(`<g transform="translate(-344 176) scale(.72)">`)
	} else {
		b.WriteString("<g>")
	}
	switch id {
	case "genshin":
		peaks(&b)
	case "zzz":
		nightRadio(&b)
	case "wuwa":
		tide(&b)
	}
	b.WriteString("</g></svg>")
	return b.String()
}

func peaks(b *strings.Builder) {
	// A layered mountain pass, pale sun and suspension bridge.
	fmt.Fprintf(b, `<g fill="%[1]s">
 <path opacity=".19" d="M0 0H1280V640H0Z"/>
 <circle opacity=".13" cx="888" cy="284" r="226"/>
 <circle opacity=".19" cx="888" cy="284" r="191"/>
 <circle cx="888" cy="284" r="153"/>
 <path fill="%[2]s" opacity=".68" d="M431 254H781L746 264H415ZM1010 208H1252L1221 217H991ZM930 309H1214L1174 318H910Z"/>
 <g stroke="%[2]s" fill="none" stroke-width="3" opacity=".83"><path d="M787 192q12 0 18 9 5-12 18-15M825 164q9 0 13 6 3-9 14-11M849 182q7-1 11 5 3-7 10-8"/></g>
 <path fill="%[3]s" opacity=".38" d="M0 438L520 190 630 285 687 252 804 387 892 296 960 333 1108 180 1280 300V720H0Z"/>
 <path fill="%[3]s" opacity=".68" d="M0 362L385 276 535 405 702 279 786 339 885 441 1038 350 1095 374 1225 195 1280 209V720H0Z"/>
 <path fill="%[3]s" d="M0 235L384 266 575 415 688 355 767 384 827 599 929 595 1008 360 1085 285 1130 313 1280 162V720H0Z"/>
 <path fill="%[4]s" d="M0 361L494 346 634 483 772 446 851 663 992 535 1043 402 1131 352 1280 283V720H0Z"/>
 <g fill="none" stroke="%[3]s" stroke-width="6"><path d="M736 375Q880 467 1047 342M736 354Q880 446 1047 321"/><path stroke-width="3" d="M793 380v26m37-17v24m38-19v23m39-26v22m39-30v22m37-37v22"/></g>
 <path fill="%[3]s" d="M676 369l15-152 7-10 9 10 12 155Zm-15-139 37-27 36 27-37-8Zm10-35 27-25 26 25-26-4Zm24-46h5v88h-5Z"/>
 <path d="M691 247h5v15h-5Zm10 0h5v15h-5Z"/>
 </g>`, accents[2], tokenText, tokenSurface, tokenBaseBG)
}

func nightRadio(b *strings.Builder) {
	fmt.Fprintf(b, `<g fill="%[1]s">
 <path opacity=".22" d="M0 0H1280V720H0Z"/>
 <path d="M777 0H1280V702H351Z"/>
 <path fill="%[2]s" d="M1087 0h42L694 720h-42Zm66 0h14L733 720h-14Z"/>
 <path fill="%[3]s" opacity=".82" d="M1265 0h15v92L900 720h-73Z"/>
 <g transform="translate(881 304) rotate(-16)">
 <circle r="219" fill="%[2]s" stroke="%[3]s" stroke-width="6"/>
 <circle r="202" fill="%[4]s"/>`, accents[3], tokenBaseBG, tokenText, tokenSurface)
	for i := 0; i < 13; i++ {
		fmt.Fprintf(b, `<circle r="%d" fill="none" stroke="%s" stroke-opacity=".24" stroke-width="1.5"/>`, 195-i*8, tokenText)
	}
	fmt.Fprintf(b, `<path fill="%[1]s" opacity=".16" d="M-160-120A200 200 0 0 1-86-180L0 0 160 120A200 200 0 0 1 86 180Z"/>
 <circle r="87" fill="%[2]s"/><circle r="70" fill="none" stroke="%[1]s" stroke-width="3"/>
 <circle r="21" fill="%[3]s"/><circle r="9" fill="%[1]s"/>
 <path d="M252-113v161l-96 79" fill="none" stroke="%[3]s" stroke-width="30"/>
 <path d="M252-119V46l-96 79" fill="none" stroke="%[1]s" stroke-width="13"/>
 <circle cx="252" cy="-119" r="32" fill="%[3]s"/><circle cx="252" cy="-119" r="13" fill="%[1]s"/>
 <path fill="%[3]s" d="M123 135l55-43 28 34-56 43Z"/>
 </g></g>`, tokenText, accents[3], tokenBaseBG)
}

func tide(b *strings.Builder) {
	fmt.Fprintf(b, `<g fill="%[1]s">
 <path opacity=".2" d="M0 0H1280V720H0Z"/>
 <circle cx="910" cy="297" r="194" opacity=".17"/>
 <circle cx="910" cy="297" r="155" opacity=".30"/>
 <circle cx="910" cy="297" r="112" fill="%[2]s"/>
 <path fill="%[3]s" d="M0 303Q320 202 681 345T1280 220V720H0Z"/>
 <path d="M0 450Q501 553 776 367T1280 405V720H0Z"/>
 <path fill="%[4]s" d="M0 387Q453 255 747 388T1280 313V720H0Z"/>
 </g>`, accents[1], tokenText, tokenSurface, tokenBaseBG)
	for i := 0; i < 12; i++ {
		fmt.Fprintf(b, `<path fill="none" stroke="%s" stroke-width="2" opacity=".52" transform="translate(0 %d)" d="M0 411Q453 291 747 405T1280 330"/>`, accents[1], i*9)
	}
}
