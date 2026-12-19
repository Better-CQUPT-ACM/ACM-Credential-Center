<template>
  <svg class="river-city" viewBox="0 0 1440 480" preserveAspectRatio="none" aria-hidden="true"
    focusable="false" fill="none" stroke-linecap="round" stroke-linejoin="round">
    <defs>
      <linearGradient id="river-mist" x2="0" y2="1">
        <stop stop-color="currentColor" stop-opacity=".19" />
        <stop offset="1" stop-color="currentColor" stop-opacity="0" />
      </linearGradient>
      <linearGradient id="river-water" x2="0" y2="1">
        <stop stop-color="currentColor" stop-opacity=".03" />
        <stop offset="1" stop-color="currentColor" stop-opacity=".105" />
      </linearGradient>
      <pattern id="river-lattice" width="9" height="13" patternUnits="userSpaceOnUse">
        <path d="M1 1h6v9H1zM4 1v9M1 5h6" stroke="currentColor" stroke-width=".75" />
      </pattern>
      <pattern id="river-glass" width="5" height="5" patternUnits="userSpaceOnUse">
        <path d="M1 0v4" stroke="currentColor" stroke-width="1.5" />
      </pattern>
      <g id="river-roof" stroke="currentColor">
        <path d="M-8 2Q3 8 18-10L37-12Q52 5 65-1L57 6 1 9Z" fill="var(--bank)" />
        <path d="M-8 2Q3 8 18-10L37-12Q52 5 65-1L57 6 1 9Z"
          fill="currentColor" fill-opacity=".36" stroke="none" />
        <path d="M-7 3Q1 8 12 6L54 4Q61 3 65-1M15-12q1 3 5 2l15-2q4 0 5-3M12 6l10-15m-2 14 5-13m3 12 1-13m7 13-3-13m11 12-7-12m14 12-9-8" stroke-width=".85" />
      </g>
      <g id="river-house" stroke="currentColor">
        <path d="M3 7h51v23H3Z" fill="var(--bank)" />
        <path d="M5 9h47v13H5Z" fill="url(#river-lattice)" />
        <path d="M2 21h52v8H2Z" fill="currentColor" fill-opacity=".18" />
        <path d="M7 21v8m5-8v8m5-8v8m5-8v8m5-8v8m5-8v8m5-8v8m5-8v8m5-8v8M0 25h56M0 30h57" />
        <use href="#river-roof" />
      </g>
      <g id="river-pier" stroke="currentColor">
        <path d="M0 0v52m3-52v51m11-51v52m3-52v50M2 5l13 22L3 47M15 5 2 27l12 20" />
      </g>
      <g id="river-rail" stroke="currentColor">
        <path d="M0 0v-8q0-4 4-4h39q4 0 4 4v8Z" fill="var(--bank)" />
        <path d="M5-7h7m5 0h6m5 0h5m5 0h4" stroke-width="3.2" />
        <path d="M2-2h43M7 0v2m31-2v2" />
      </g>
      <path id="river-ripple" d="M0 0h21l11-2h43m-53 6h34m8 0h5m7-5h17m-61 9h11" />
    </defs>

    <!-- Layers of mountain ridges dissolve into the river valley. -->
    <g fill="url(#river-mist)">
      <path opacity=".55" d="M0 132q13-5 35 0c27 5 44-30 58-28s17-15 34-11c13 3 18 17 34 15
        27-5 42 29 72 36s34-11 56-5c45 11 39 35 92 45 22 4 34 24 61 21l66 32v103H0Z" />
      <path opacity=".56" d="M917 253c53-14 62-36 89-40s57-47 85-47q22 1 49-21c25-21 31 6 68-13
        35-18 44 21 73 10 12-4 20 1 31-5 21-10 23-23 45-22s27-16 50-11q15 5 33-14v235H917Z" />
      <path opacity=".8" d="M0 187c22 13 53-15 72-19s26-17 47-5c39 24 69-7 105 7 24 10 45 36 63 31
        14-4 36-27 53-18s28 32 70 42l98 55v78H0Z" />
      <path opacity=".88" d="M943 312c31 0 95-75 127-81 44-8 63-59 85-53 38 11 47 54 89 38
        45-17 51-60 92-55s71 34 104 9v186H943Z" />
    </g>
    <g stroke="currentColor" opacity=".135">
      <path d="M0 209q20-15 43-12t64-22m-61 32q22-5 31-15M127 152h84m-38 4h78m-35-4h11M255 211q35 0 62-22t48 9m-29-6 28 19m-34-12 17 11" />
      <path d="M1028 231q19-12 41-13t44-23m23-18q17-12 39 8l18 16m-28-9 23 15m116-60q28-25 55-26m-70 34 27-12m-196 9h58m6 0h11m-126 4h81" />
    </g>
    <path d="M0 317q225-21 479 13c234 22 346-9 543-8l418-7v165H0Z" fill="url(#river-water)" />

    <!-- A stepped waterfront of overhanging eaves and timber galleries. -->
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
      <path d="M0 304 48 313 114 326 174 330 201 338 241 341 279 350 316 353 290 360 193 368 120 382 62 385 0 398Z"
        fill="currentColor" fill-opacity=".41" />
      <use href="#river-pier" x="10" y="311" /><use href="#river-pier" x="32" y="313" />
      <use href="#river-pier" x="57" y="316" /><use href="#river-pier" x="80" y="317" />
      <use href="#river-pier" x="114" y="313" /><use href="#river-pier" x="146" y="311" />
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
      <path d="M0 390 75 378l49-2 61-11h42l46-11 46-3 25-5M0 401l76-15 67-5 38-9 62-3 30-9 64-6" stroke-width="2" />
    </g>

    <!-- The glass towers at the confluence, behind the bridge. -->
    <g opacity=".17" fill="currentColor">
      <path d="M1220 320v-41h18v-20h13v-8h8v-30h19v48h10v-55h13v61h13v-22h12v-17h43v-6h53v-33h18v135Z" />
      <path d="M1295 278q8-44 3-105l18-6q7 61-3 111Zm24 0q10-70 4-132l20-9q7 74-6 141Zm27 0q8-77 6-157l21 5q0 87-11 152Zm30 0q18-82 14-144l17 7q2 65-13 137Zm25 0q17-54 15-118l18 8q1 57-14 110Z" />
      <path d="M1290 188q70-15 145-1l7 7-8 5q-67-13-141 0Z" />
    </g>
    <path d="M1301 174 1315 170 1312 260 1300 255ZM1327 147 1341 141 1336 260 1324 254ZM1354 124 1370 130 1362 251 1349 253ZM1391 140 1406 147 1398 238 1381 259Z"
      fill="url(#river-glass)" opacity=".15" />
    <path d="M955 333q42-4 96-18l34 2 38-14 38 11 74 4 58-11 67 5 80-24v87l-114-13-118-14-106-7Z" fill="currentColor" opacity=".13" />
    <g stroke="currentColor" opacity=".38">
      <path d="M1030 333l8-111h4l12 111m-17-75h8m-11 45h16M945 330l95-104 82 85m-163 18 81-96 69 80m-132 14 63-86 54 73m-97 11 43-76 37 67" opacity=".7" />
      <g stroke-width=".9">
        <path v-for="n in 10" :key="n" :d="`M${1040 + n * 16} ${320 - n * 1.6} L1214 ${124 + n * 7} M1223 ${124 + n * 7} L${1422 - n * 18} ${282 + n * 1.8}`" />
      </g>
      <path d="M1197 378 1213 122 1223 122 1244 379 1233 378 1229 310 1210 310 1207 378Z
        M1211 289h16l-8-112Z" fill="var(--bank)" fill-rule="evenodd" stroke-width="2" />
      <path d="M1217 123 1202 377m17-248 20 247m-26-199 9-1M1189 378h64l7 6h-77Z" fill="currentColor" fill-opacity=".32" />
      <g transform="translate(905 333) rotate(-5.65)">
        <path d="M0 1H542v8H0ZM0 12H542" fill="currentColor" fill-opacity=".42" />
        <path d="M2 8h538" stroke-dasharray="1 5" stroke-width="5" />
        <path d="M63 12v15m4-15v15m118-15v30m5-30v31m270-31v59m7-59v60" stroke-width="3" />
        <use href="#river-rail" x="340" y="-1" />
        <use href="#river-rail" x="390" y="-1" />
        <use href="#river-rail" x="440" y="-1" />
        <path d="M328-1q4-12 12-12h5m-13 6h6M487-1h6" />
      </g>
    </g>
    <g stroke="currentColor" opacity=".18">
      <path d="M1440 351l-40 4-18-6-68-5-35-7-68-2m229 22-79-4-42-5-45-7m-85 1-71-3-37 2m-79-3 37-3M0 408h65l48-6h47m-39-8 52-3h34l25-4h64m-22-18 66-5 69 2 62-5" />
      <use href="#river-ripple" x="287" y="378" /><use href="#river-ripple" x="11" y="425" />
      <use href="#river-ripple" x="155" y="412" /><use href="#river-ripple" x="322" y="429" />
      <use href="#river-ripple" x="112" y="451" /><use href="#river-ripple" x="1045" y="367" />
      <use href="#river-ripple" x="1156" y="389" /><use href="#river-ripple" x="1267" y="408" />
      <use href="#river-ripple" x="1379" y="384" /><use href="#river-ripple" x="1108" y="436" />
      <path d="M0 465h69m146-21h58l39-4h37m-61 18h124m-41-5h65m548-43h116l14-3h72m9-5h54m-44 11h38m-49 8h57m-48 9h31m87 17h43l19-4h58m-159 21h63m18 0h22m-274-5h75" />
    </g>
    <g transform="translate(340 393)" stroke="currentColor" opacity=".32">
      <path d="M0 1h67l-9 6H12ZM16 0v-7h36v7m-41-7h45m-35-1v-6h15v6M29-14v-7m-7 17h7m4 0h7m4 0h4" fill="currentColor" fill-opacity=".4" />
      <path d="M-31 9H76m-59 4h36m-99-2h10" opacity=".7" />
    </g>
  </svg>
</template>

<style scoped>
.river-city {
  --bank: light-dark(#f1f6ef, #092b25);
  position: absolute;
  inset: auto 0 0;
  width: 100%;
  height: 54%;
  pointer-events: none;
  color: light-dark(#326d5e, #87baa6);
  stroke-width: 1.25;
}
@media (max-width: 800px) {
  .river-city { height: 36%; opacity: .72 }
}
@media (max-width: 560px) {
  .river-city { height: 23%; opacity: .52 }
}
</style>
