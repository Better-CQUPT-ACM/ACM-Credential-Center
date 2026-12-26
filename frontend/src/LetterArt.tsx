import { useId, type SVGProps } from 'react'
import logo from './club.png'

export function ClubBadge({ gold, ...props }: SVGProps<SVGSVGElement> & { gold?: boolean }) {
  const id = useId()
  return (
    <svg {...props} viewBox="187 0 940 940" aria-hidden="true" focusable="false">
      <defs>
        <clipPath id={id + '-badge'}>
          <path d="M645 11C780 33 908 134 987 246Q1030 233 1059 267Q1090 273 1089 327L1096 390Q1122 451 1102 474C1124 741 920 852 650 935C352 853 195 718 202 500C208 273 430 43 645 11Z" />
        </clipPath>
        {gold && (
          <filter id={id + '-emboss'} colorInterpolationFilters="sRGB">
            <feColorMatrix values="0 0 0 0 .36  0 0 0 0 .16  0 0 0 0 .03  -.32 -1.06 -.12 0 1.43" />
            <feDropShadow dx="0" dy="9" stdDeviation="2" floodColor="#fff3bd" />
          </filter>
        )}
      </defs>
      <image
        href={logo}
        width="1280"
        height="960"
        clipPath={'url(#' + id + '-badge)'}
        filter={gold ? 'url(#' + id + '-emboss)' : undefined}
      />
    </svg>
  )
}

export function EnvelopePocket({ opened }: { opened: boolean }) {
  const id = useId() + '-'
  const paint = (name: string) => 'url(#' + id + name + ')'
  return (
    <div className={opened ? 'envelope-pocket opened' : 'envelope-pocket'} aria-hidden="true">
      <svg className="back" viewBox="0 0 560 224" fill="none">
        <defs>
          <linearGradient id={id + 'inside'} x2="0" y2="1">
            <stop stopColor="#21493a" />
            <stop offset=".48" stopColor="#0d332a" />
            <stop offset="1" stopColor="#051d19" />
          </linearGradient>
          <linearGradient id={id + 'thread'} x1="0" y1=".15" x2="1" y2=".7">
            <stop stopColor="#ab8341" />
            <stop offset=".17" stopColor="#f4d795" />
            <stop offset=".33" stopColor="#bd9954" />
            <stop offset=".52" stopColor="#f7dc93" />
            <stop offset=".72" stopColor="#9d7839" />
            <stop offset=".9" stopColor="#dfc183" />
            <stop offset="1" stopColor="#976e33" />
          </linearGradient>
          <filter id={id + 'fibre'} x="0" y="0" width="100%" height="100%" colorInterpolationFilters="sRGB">
            <feTurbulence type="fractalNoise" baseFrequency=".68 .92" numOctaves="3" seed="27" stitchTiles="stitch" />
            <feColorMatrix type="saturate" values="0" />
            <feComponentTransfer>
              <feFuncR type="linear" slope="3" intercept="-1" />
              <feFuncG type="linear" slope="3" intercept="-1" />
              <feFuncB type="linear" slope="3" intercept="-1" />
            </feComponentTransfer>
          </filter>
          <pattern id={id + 'grain'} width="112" height="112" patternUnits="userSpaceOnUse">
            <rect width="112" height="112" fill="white" filter={paint('fibre')} />
          </pattern>
          <filter id={id + 'shadow'} x="-25%" y="-30%" width="150%" height="170%">
            <feDropShadow dx="0" dy="9" stdDeviation="10" floodColor="#261c08" floodOpacity=".23" />
          </filter>
          <filter id={id + 'fold-shadow'} x="-10%" y="-30%" width="120%" height="150%">
            <feDropShadow dx="0" dy="-2" stdDeviation="3" floodColor="#021912" floodOpacity=".46" />
          </filter>
        </defs>
        <rect y="1" width="560" height="223" rx="7" fill={paint('inside')} filter={paint('shadow')} />
        <rect y="1" width="560" height="223" rx="7" className="texture" fill={paint('grain')} />
        <path d="M7 35V11Q7 8 10 8H550Q553 8 553 11V35" stroke={paint('thread')} strokeWidth=".8" />
      </svg>

      <svg viewBox="0 0 560 224" fill="none">
        <defs>
          <linearGradient id={id + 'sides'} x2=".94" y2=".65">
            <stop stopColor="#275c4a" />
            <stop offset=".22" stopColor="#194b3d" />
            <stop offset=".55" stopColor="#0e3c32" />
            <stop offset=".78" stopColor="#184b3b" />
            <stop offset="1" stopColor="#0e372d" />
          </linearGradient>
          <path
            id={id + 'pocket'}
            d="M2 3L91 76L214 154Q224 160 239 160H321Q336 160 346 154L469 76L558 3Q560 5 560 8V217Q560 224 553 224H7Q0 224 0 217V8Q0 5 2 3Z"
          />
          <path id={id + 'side-edge'} d="M2 3L91 76L214 154Q224 160 239 160H321Q336 160 346 154L469 76L558 3" />
        </defs>
        <use href={'#' + id + 'pocket'} fill={paint('sides')} filter={paint('fold-shadow')} />
        <use href={'#' + id + 'pocket'} className="texture" fill={paint('grain')} />
        <use href={'#' + id + 'side-edge'} stroke="#7ba88d" strokeOpacity=".45" />
        <path d="M7 217V16L87 82L218 165H342L473 82L553 16V217" stroke={paint('thread')} strokeWidth="1.1" />
        <path d="M11 216V24L85 85L216 169H344L475 85L549 24V216" stroke={paint('thread')} strokeWidth=".6" />
      </svg>

      <svg className="front" viewBox="0 0 560 224" fill="none">
        <defs>
          <radialGradient id={id + 'face'} cx=".42" cy="0" r=".92">
            <stop stopColor="#2d6550" />
            <stop offset=".45" stopColor="#1b5040" />
            <stop offset=".78" stopColor="#114134" />
            <stop offset="1" stopColor="#0d362c" />
          </radialGradient>
          <path id={id + 'flap'} d="M1 220L247 124Q280 111 313 124L559 220Q558 224 552 224H8Q2 224 1 220Z" />
        </defs>
        <use href={'#' + id + 'flap'} fill={paint('face')} filter={paint('fold-shadow')} />
        <use href={'#' + id + 'flap'} fill={paint('grain')} className="texture" />
        <path d="M2 220L247 124Q280 111 313 124L558 220" stroke="#7fa18b" strokeOpacity=".68" />
        <path d="M26 217L249 130Q280 118 311 130L534 217Z" stroke={paint('thread')} strokeWidth="1.1" />
        <path d="M46 213L251 133Q280 122 309 133L514 213Z" stroke={paint('thread')} strokeWidth=".6" />
      </svg>

      <svg className="seal" viewBox="0 0 560 224" fill="none">
        <defs>
          <linearGradient id={id + 'gold'} x1=".14" y1="0" x2=".86" y2="1">
            <stop stopColor="#87521e" />
            <stop offset=".11" stopColor="#f4d27b" />
            <stop offset=".22" stopColor="#ffeaaa" />
            <stop offset=".4" stopColor="#d3a04a" />
            <stop offset=".58" stopColor="#a9661f" />
            <stop offset=".75" stopColor="#f4cd73" />
            <stop offset=".89" stopColor="#bd812c" />
            <stop offset="1" stopColor="#754217" />
          </linearGradient>
          <linearGradient id={id + 'rim'} x1=".23" y1=".03" x2=".7" y2="1">
            <stop stopColor="#84501b" />
            <stop offset=".28" stopColor="#b87827" />
            <stop offset=".63" stopColor="#e7b35c" />
            <stop offset=".86" stopColor="#fff1b8" />
            <stop offset="1" stopColor="#e4ad47" />
          </linearGradient>
          <radialGradient id={id + 'honey'} cx=".34" cy=".23" r=".78">
            <stop stopColor="#f6d17d" />
            <stop offset=".45" stopColor="#e4b256" />
            <stop offset=".83" stopColor="#c28b39" />
            <stop offset="1" stopColor="#ac712d" />
          </radialGradient>
          <filter id={id + 'wax-shadow'} x="-35%" y="-30%" width="170%" height="180%">
            <feDropShadow dx="0" dy="5" stdDeviation="4" floodColor="#07160e" floodOpacity=".58" />
          </filter>
          <path
            id={id + 'wax'}
            d="M-2-42C5-44 9-40 15-40S24-38 28-34C34-30 33-27 37-23C42-19 40-14 42-9C45-3 42 2 42 7C43 14 39 16 37 22C34 29 31 28 28 33C25 38 18 38 14 41C8 44 4 41-2 42C-9 44-13 40-18 39C-25 38-27 33-31 30C-37 26-36 21-40 16C-44 11-41 6-43 1C-45-6-41-10-41-15C-39-21-36-21-33-27C-31-32-25-33-22-37C-17-41-11-39-8-41Z"
          />
        </defs>
        <g transform="translate(280 137) scale(1.1)">
          <use href={'#' + id + 'wax'} y="2" fill="#75421a" filter={paint('wax-shadow')} />
          <use href={'#' + id + 'wax'} fill={paint('gold')} stroke={paint('rim')} />
          <circle r="38.4" fill={paint('rim')} stroke={paint('gold')} strokeWidth="1.8" />
          <circle r="36.4" fill={paint('gold')} stroke="#9d6424" strokeWidth=".65" />
          <circle r="33.5" fill={paint('honey')} stroke={paint('rim')} strokeWidth="2.3" />
          <ClubBadge x="-33" y="-33" width="66" height="66" gold />
          <use href={'#' + id + 'wax'} fill={paint('grain')} className="texture" />
        </g>
      </svg>
    </div>
  )
}

export function RiverCity() {
  return (
    <svg
      className="river-city"
      viewBox="0 0 1440 480"
      preserveAspectRatio="none"
      aria-hidden="true"
      focusable="false"
      fill="none"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <defs>
        <linearGradient id="river-mist" x2="0" y2="1">
          <stop stopColor="currentColor" stopOpacity=".19" />
          <stop offset="1" stopColor="currentColor" stopOpacity="0" />
        </linearGradient>
        <linearGradient id="river-water" x2="0" y2="1">
          <stop stopColor="currentColor" stopOpacity=".03" />
          <stop offset="1" stopColor="currentColor" stopOpacity=".105" />
        </linearGradient>
        <pattern id="river-lattice" width="9" height="13" patternUnits="userSpaceOnUse">
          <path d="M1 1h6v9H1zM4 1v9M1 5h6" stroke="currentColor" strokeWidth=".75" />
        </pattern>
        <pattern id="river-glass" width="5" height="5" patternUnits="userSpaceOnUse">
          <path d="M1 0v4" stroke="currentColor" strokeWidth="1.5" />
        </pattern>
        <g id="river-roof" stroke="currentColor">
          <path d="M-8 2Q3 8 18-10L37-12Q52 5 65-1L57 6 1 9Z" fill="var(--bank)" />
          <path d="M-8 2Q3 8 18-10L37-12Q52 5 65-1L57 6 1 9Z" fill="currentColor" fillOpacity=".36" stroke="none" />
          <path
            d="M-7 3Q1 8 12 6L54 4Q61 3 65-1M15-12q1 3 5 2l15-2q4 0 5-3M12 6l10-15m-2 14 5-13m3 12 1-13m7 13-3-13m11 12-7-12m14 12-9-8"
            strokeWidth=".85"
          />
        </g>
        <g id="river-house" stroke="currentColor">
          <path d="M3 7h51v23H3Z" fill="var(--bank)" />
          <path d="M5 9h47v13H5Z" fill="url(#river-lattice)" />
          <path d="M2 21h52v8H2Z" fill="currentColor" fillOpacity=".18" />
          <path d="M7 21v8m5-8v8m5-8v8m5-8v8m5-8v8m5-8v8m5-8v8m5-8v8m5-8v8M0 25h56M0 30h57" />
          <use href="#river-roof" />
        </g>
        <g id="river-pier" stroke="currentColor">
          <path d="M0 0v52m3-52v51m11-51v52m3-52v50M2 5l13 22L3 47M15 5 2 27l12 20" />
        </g>
        <g id="river-rail" stroke="currentColor">
          <path d="M0 0v-8q0-4 4-4h39q4 0 4 4v8Z" fill="var(--bank)" />
          <path d="M5-7h7m5 0h6m5 0h5m5 0h4" strokeWidth="3.2" />
          <path d="M2-2h43M7 0v2m31-2v2" />
        </g>
        <path id="river-ripple" d="M0 0h21l11-2h43m-53 6h34m8 0h5m7-5h17m-61 9h11" />
      </defs>

      <g fill="url(#river-mist)">
        <path
          opacity=".55"
          d="M0 132q13-5 35 0c27 5 44-30 58-28s17-15 34-11c13 3 18 17 34 15
        27-5 42 29 72 36s34-11 56-5c45 11 39 35 92 45 22 4 34 24 61 21l66 32v103H0Z"
        />
        <path
          opacity=".56"
          d="M917 253c53-14 62-36 89-40s57-47 85-47q22 1 49-21c25-21 31 6 68-13
        35-18 44 21 73 10 12-4 20 1 31-5 21-10 23-23 45-22s27-16 50-11q15 5 33-14v235H917Z"
        />
        <path
          opacity=".8"
          d="M0 187c22 13 53-15 72-19s26-17 47-5c39 24 69-7 105 7 24 10 45 36 63 31
        14-4 36-27 53-18s28 32 70 42l98 55v78H0Z"
        />
        <path
          opacity=".88"
          d="M943 312c31 0 95-75 127-81 44-8 63-59 85-53 38 11 47 54 89 38
        45-17 51-60 92-55s71 34 104 9v186H943Z"
        />
      </g>
      <g stroke="currentColor" opacity=".135">
        <path d="M0 209q20-15 43-12t64-22m-61 32q22-5 31-15M127 152h84m-38 4h78m-35-4h11M255 211q35 0 62-22t48 9m-29-6 28 19m-34-12 17 11" />
        <path d="M1028 231q19-12 41-13t44-23m23-18q17-12 39 8l18 16m-28-9 23 15m116-60q28-25 55-26m-70 34 27-12m-196 9h58m6 0h11m-126 4h81" />
      </g>
      <path d="M0 317q225-21 479 13c234 22 346-9 543-8l418-7v165H0Z" fill="url(#river-water)" />

      <g fill="currentColor" opacity=".12">
        <path d="M0 180l21-2v19h11v-28l16-3v-5h9v7l10 1v40h18v-23h11v-44h6v-9h10v9h7v46h9v-28h15v60h8v-22h22v53h19v-33h15v-7h7v6h5v34h13v-17h17v20h7v-12h11v23l34 1v17H0Z" />
        <path d="M0 262l194 29 59 12 43 14 39 2 50 18 62 4-110 9L0 384Z" />
      </g>
      <g stroke="currentColor" opacity=".22">
        <path d="M0 262q43-19 95-8l79 18 43-3 20 13 18-2 23 14 26 2 11 9 35 7 21 12 48 5m-108-20 26 10 17 1 12 8 48 6m-150-43 17 10 17 1" />
        <path d="M100 178v-28m5 27v-27m5 29v-29m5 32v-32m17 36v-21m5 30v-30m22 43v-6h9v9m39 36v-22h9v23" />
        <use href="#river-house" transform="translate(212 251) scale(.76)" />
        <use href="#river-house" transform="translate(257 272) scale(.6)" />
        <use href="#river-house" transform="translate(289 291) scale(.5)" />
      </g>
      <g stroke="currentColor" opacity=".39">
        <path
          d="M0 304 48 313 114 326 174 330 201 338 241 341 279 350 316 353 290 360 193 368 120 382 62 385 0 398Z"
          fill="currentColor"
          fillOpacity=".41"
        />
        <use href="#river-pier" x="10" y="311" />
        <use href="#river-pier" x="32" y="313" />
        <use href="#river-pier" x="57" y="316" />
        <use href="#river-pier" x="80" y="317" />
        <use href="#river-pier" x="114" y="313" />
        <use href="#river-pier" x="146" y="311" />
        <use href="#river-pier" transform="translate(185 321) scale(.8)" />
        <use href="#river-pier" transform="translate(215 326) scale(.6)" />
        <use href="#river-house" transform="translate(93 206) scale(.92)" />
        <use href="#river-house" transform="translate(90 232)" />
        <use href="#river-house" transform="translate(89 260)" />
        <use href="#river-house" transform="translate(153 243) scale(.85)" />
        <use href="#river-house" transform="translate(149 267) scale(.94)" />
        <use href="#river-house" transform="translate(199 275) scale(.84)" />
        <use href="#river-house" transform="translate(238 295) scale(.72)" />
        <use href="#river-house" transform="translate(134 294) scale(1.12)" />
        <use href="#river-house" transform="translate(198 303) scale(.83)" />
        <use href="#river-house" transform="translate(63 281) scale(1.3)" />
        <use href="#river-house" transform="translate(17 194) scale(1.21)" />
        <use href="#river-house" transform="translate(12 228) scale(1.38)" />
        <use href="#river-house" transform="translate(-15 261) scale(1.5)" />
        <use href="#river-house" transform="translate(-24 302) scale(1.65)" />
        <path d="M0 369 70 358 110 358 151 349 188 345 212 347 241 340 268 341 292 332m-263 46 58-12h36l40-9 46-2 27-7 32 1" />
        <path d="M0 390 75 378l49-2 61-11h42l46-11 46-3 25-5M0 401l76-15 67-5 38-9 62-3 30-9 64-6" strokeWidth="2" />
      </g>

      <g opacity=".17" fill="currentColor">
        <path d="M1220 320v-41h18v-20h13v-8h8v-30h19v48h10v-55h13v61h13v-22h12v-17h43v-6h53v-33h18v135Z" />
        <path d="M1295 278q8-44 3-105l18-6q7 61-3 111Zm24 0q10-70 4-132l20-9q7 74-6 141Zm27 0q8-77 6-157l21 5q0 87-11 152Zm30 0q18-82 14-144l17 7q2 65-13 137Zm25 0q17-54 15-118l18 8q1 57-14 110Z" />
        <path d="M1290 188q70-15 145-1l7 7-8 5q-67-13-141 0Z" />
      </g>
      <path
        d="M1301 174 1315 170 1312 260 1300 255ZM1327 147 1341 141 1336 260 1324 254ZM1354 124 1370 130 1362 251 1349 253ZM1391 140 1406 147 1398 238 1381 259Z"
        fill="url(#river-glass)"
        opacity=".15"
      />
      <path
        d="M955 333q42-4 96-18l34 2 38-14 38 11 74 4 58-11 67 5 80-24v87l-114-13-118-14-106-7Z"
        fill="currentColor"
        opacity=".13"
      />
      <g stroke="currentColor" opacity=".38">
        <path
          d="M1030 333l8-111h4l12 111m-17-75h8m-11 45h16M945 330l95-104 82 85m-163 18 81-96 69 80m-132 14 63-86 54 73m-97 11 43-76 37 67"
          opacity=".7"
        />
        <g strokeWidth=".9">
          {Array.from({ length: 10 }, (_, index) => {
            const n = index + 1
            return (
              <path
                key={n}
                d={`M${1040 + n * 16} ${320 - n * 1.6} L1214 ${124 + n * 7} M1223 ${124 + n * 7} L${1422 - n * 18} ${282 + n * 1.8}`}
              />
            )
          })}
        </g>
        <path
          d="M1197 378 1213 122 1223 122 1244 379 1233 378 1229 310 1210 310 1207 378Z
        M1211 289h16l-8-112Z"
          fill="var(--bank)"
          fillRule="evenodd"
          strokeWidth="2"
        />
        <path
          d="M1217 123 1202 377m17-248 20 247m-26-199 9-1M1189 378h64l7 6h-77Z"
          fill="currentColor"
          fillOpacity=".32"
        />
        <g transform="translate(905 333) rotate(-5.65)">
          <path d="M0 1H542v8H0ZM0 12H542" fill="currentColor" fillOpacity=".42" />
          <path d="M2 8h538" strokeDasharray="1 5" strokeWidth="5" />
          <path d="M63 12v15m4-15v15m118-15v30m5-30v31m270-31v59m7-59v60" strokeWidth="3" />
          <use href="#river-rail" x="340" y="-1" />
          <use href="#river-rail" x="390" y="-1" />
          <use href="#river-rail" x="440" y="-1" />
          <path d="M328-1q4-12 12-12h5m-13 6h6M487-1h6" />
        </g>
      </g>
      <g stroke="currentColor" opacity=".18">
        <path d="M1440 351l-40 4-18-6-68-5-35-7-68-2m229 22-79-4-42-5-45-7m-85 1-71-3-37 2m-79-3 37-3M0 408h65l48-6h47m-39-8 52-3h34l25-4h64m-22-18 66-5 69 2 62-5" />
        <use href="#river-ripple" x="287" y="378" />
        <use href="#river-ripple" x="11" y="425" />
        <use href="#river-ripple" x="155" y="412" />
        <use href="#river-ripple" x="322" y="429" />
        <use href="#river-ripple" x="112" y="451" />
        <use href="#river-ripple" x="1045" y="367" />
        <use href="#river-ripple" x="1156" y="389" />
        <use href="#river-ripple" x="1267" y="408" />
        <use href="#river-ripple" x="1379" y="384" />
        <use href="#river-ripple" x="1108" y="436" />
        <path d="M0 465h69m146-21h58l39-4h37m-61 18h124m-41-5h65m548-43h116l14-3h72m9-5h54m-44 11h38m-49 8h57m-48 9h31m87 17h43l19-4h58m-159 21h63m18 0h22m-274-5h75" />
      </g>
      <g transform="translate(340 393)" stroke="currentColor" opacity=".32">
        <path
          d="M0 1h67l-9 6H12ZM16 0v-7h36v7m-41-7h45m-35-1v-6h15v6M29-14v-7m-7 17h7m4 0h7m4 0h4"
          fill="currentColor"
          fillOpacity=".4"
        />
        <path d="M-31 9H76m-59 4h36m-99-2h10" opacity=".7" />
      </g>
    </svg>
  )
}

export function ChongqingStamp() {
  return (
    <svg className="stamp" viewBox="0 0 156 108" fill="none" aria-hidden="true">
      <defs>
        <mask id="stamp-perforations">
          <rect
            width="72"
            height="84"
            fill="white"
            stroke="black"
            strokeWidth="4.6"
            strokeLinecap="round"
            strokeDasharray=".01 5.99"
          />
        </mask>
        <path id="postmark-arc" d="M-21 0a21 21 0 1 1 42 0" />
      </defs>
      <g transform="translate(75 5) rotate(8 36 42)" mask="url(#stamp-perforations)">
        <rect width="72" height="84" fill="#f6ecd1" />
        <rect x="4.5" y="4.5" width="63" height="75" fill="#196151" stroke="#205749" />
        <path fill="#fae9ba" d="M8 8h56v57H8z" />
        <circle cx="48" cy="25" r="11" fill="#ecae55" />
        <path fill="#b5c4a0" d="M8 37l6-7 10 10 9-4 7 1 6-6 7 3 11-9v38H8z" />
        <path fill="#609680" d="M8 39l12 9 8-2 6-5 11 2 6-6 5 1 8-8v31H8z" />
        <path fill="#1f6553" d="M8 47q13 0 26 9l-8 4-18-1zm56-10L53 48 37 56l27 5z" />
        <path fill="#e9d9a7" d="M8 56h56v9H8z" />
        <path stroke="#59917d" d="M11 58h19m8 1h26m-36 2h20m-32 2h22m20 0h6" />
        <path stroke="#164f42" strokeWidth="1.1" d="M8 12l56 16M8 17l56 14M29 18l-2 8h-5m7-7 2 7" />
        <g stroke="#0f4e41" strokeLinejoin="round">
          <path d="M17 27l8-3 12 3 1 14-9 4-13-4z" fill="#f4dc9b" />
          <path d="M17 27l12 3 8-3-12-3zm-1 10 13 4 9-4v4l-9 4-13-4z" fill="#164e43" />
          <path d="M29 30v14m-9-16v10m5-9v10m8-10v10" />
        </g>
        <g fill="#134c40">
          <path d="M8 48h4v-5h3v9h4v-4h2v6l8 2H8zm56-5h-4v3h-2v-4h-3v8h-5v3h-6v3h20z" />
        </g>
        <text x="36" y="75" textAnchor="middle" fill="#fff0c9" fontFamily="serif" fontSize="7.2" letterSpacing="1.15">
          CHONGQING
        </text>
      </g>
      <g stroke="currentColor" strokeWidth="1.3" opacity=".54">
        <path d="M1 61q13 5 24-1l12-5M2 68q13 5 24-1l11-5M3 75q13 5 24-1l11-5M4 82q13 5 24-1l12-5" />
        <g transform="translate(65 68) rotate(-12)">
          <circle r="28" />
          <circle r="18" strokeWidth=".9" />
          <path d="M-13-6h26M-13 7h26" strokeWidth=".7" />
          <g fill="currentColor" stroke="none" textAnchor="middle" fontFamily="Arial,sans-serif" fontWeight="bold">
            <text fontSize="6.8" letterSpacing="1.9">
              <textPath href="#postmark-arc" startOffset="50%">
                CQUPT ACM
              </textPath>
            </text>
            <text y="4" fontSize="11" letterSpacing="1">
              ACM
            </text>
            <text y="24" fontSize="7" letterSpacing="2">
              ✦ ✦ ✦
            </text>
          </g>
        </g>
      </g>
    </svg>
  )
}

export function Flight({ opened }: { opened: boolean }) {
  return (
    <>
      <svg className="flight" aria-hidden="true" viewBox="0 0 345 200" fill="none">
        <path
          d="M1 183C75 202 199 110 148 91C98 72 113 210 260 59"
          stroke="currentColor"
          strokeWidth="1.6"
          strokeLinecap="round"
          strokeDasharray="5 8"
        />
        <g transform="translate(241 12) rotate(-7 44 36)" stroke="#236958" strokeLinejoin="round" strokeWidth="1.5">
          <path d="M4 23L86 6 22 40Z" fill="#fcfaf0" />
          <path d="M22 40L86 6 29 49 17 64Z" fill="#8ab7a6" />
          <path d="M17 64L29 45 42 50Z" fill="#477f70" />
          <path d="M86 6L29 45 62 65Z" fill="#fffdf1" />
          <path d="M29 45L62 65 63 61Z" fill="#ddae59" stroke="none" />
        </g>
        <path fill="#c59742" d="M219 15q0 9 8 10-8 1-8 10-1-9-8-10 7-1 8-10m93 90q1 6 6 7-5 0-6 7 0-7-6-7 6-1 6-7" />
      </svg>
      <svg className="balloon" viewBox="0 0 184 342" fill="none" aria-hidden="true">
        <defs>
          <radialGradient id="ac-gloss" cx=".33" cy=".24" r=".79">
            <stop stopColor="#62dbab" />
            <stop offset=".43" stopColor="#18ad76" />
            <stop offset=".79" stopColor="#067452" />
            <stop offset=".94" stopColor="#0b9262" />
            <stop offset="1" stopColor="#43b889" />
          </radialGradient>
        </defs>
        <path
          d="M87 148c-25 56 57 66 1 105-21 14-39 8-42-4s15-16 16-4c2 15-19 35-57 55"
          stroke="#55957b"
          strokeWidth="1.4"
        />
        <g transform="rotate(13 97 92)">
          <path d="M101 147l-6 12q7 3 13-1l-4-11" fill="#047f51" />
          <path
            d="M103 151c-16 1-60-32-62-77C39 38 63 13 97 12c33-2 59 22 61 56 3 42-36 82-55 83"
            fill="url(#ac-gloss)"
          />
          <path d="M56 63c1-14 11-31 24-33 8-1 3 7-4 13S62 62 60 66s-5 1-4-3" fill="#fff" opacity=".64" />
          <path d="M143 42q10 15 7 33" stroke="#d6ffcb" opacity=".56" strokeWidth="2.5" strokeLinecap="round" />
          <text
            x="101"
            y="96"
            textAnchor="middle"
            fill="#f8fff0"
            fontFamily="Arial,sans-serif"
            fontWeight="900"
            fontSize="38"
            fontStyle="italic"
          >
            {opened ? 'AC' : '0'}
          </text>
          <path d="M98 151h9" stroke="#ddae59" strokeWidth="4" strokeLinecap="round" />
        </g>
        <path
          fill="#cea154"
          d="M24 102q0 12 9 13-9 1-9 13-1-12-10-13 9-1 10-13m132 37q0 9 8 10-8 0-8 10-1-9-8-10 7-1 8-10"
        />
      </svg>
    </>
  )
}

export function Circuit() {
  return (
    <svg
      className="circuit"
      viewBox="0 0 300 80"
      stroke="currentColor"
      strokeWidth="1.35"
      strokeLinecap="round"
      strokeLinejoin="round"
      fill="none"
      aria-hidden="true"
    >
      <g id="pass-traces">
        <path d="M3 21h37l15 15h26l15 15h34M31 59h41l14-14h5M73 20h15l15 15h27M109 21l6 6h15m-21 16h21M85 74l15-15h30" />
        <circle cx="70" cy="20" r="3" />
        <circle cx="107" cy="19" r="3" />
        <circle cx="106" cy="43" r="3" />
        <circle cx="82" cy="76" r="3" />
        <circle cx="28" cy="59" r="3" />
        <path d="M138 20v-7m8 7V8m-8 56v7m8-7v10" />
      </g>
      <use href="#pass-traces" transform="translate(300 0) scale(-1 1)" />
      <rect x="130" y="20" width="40" height="44" rx="4" />
      <path d="M140 36l7 6-7 6m10 0h10" strokeWidth="2.5" />
    </svg>
  )
}
