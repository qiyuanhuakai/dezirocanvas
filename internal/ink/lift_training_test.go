//go:build lifttraining

package ink

import (
	"bufio"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"
)

// Small hand-plotted stroke families, independent of the regression
// examples. Each pair of digits is an (x,y) vertex on a 10x10 grid.
// Spaces are true lifts in the synthetic trace. No font or device data.
// These are stroke fragments for sampling. They are deliberately not a
// recognition vocabulary. Concatenating different left and right parts
// lets the model see a return in many different neighbourhoods.
var penFamilies = []string{
	"1151 21519889 7143 3989",
	"1191 4165879675 7192 8566",
	"1141 1353 23779886 9164 7497",
	"2113 5186 2574 51769986 8266 6589",
	"1353 41788977 6149 9473 6395",
	"2181 44788875 9052 6295",
	"4174 31767886 7026 7359",
	"4312 43678875 8074 6695",
	"2383 4125 41798876 9654 7579",
	"1363 33598797 7146 6193",
	"21528876 7229 4467",
	"1535 51789986 9056 5395",
	"2191 515937 1383 514738 0999",
	"2171 508969 1383 327997 6261",
	"1080 515927 1464 5389 1585",
	"2181 525945 2282 0979",
	"1181 219947 0326 2474 615988",
	"1353 425936 2373 8579 6855",
	"1353 323919 2646 72889775 9364",
	"2573 719947 2383 436658 6799",
	"2282 505928 2574 7518 6589",
	"6153 1241 311619 2464 728997 9576",
	"1191 314726 0373 61889774 9256 6597",
	"5033 612602 1191 54798876 8465 7698",
	"0151 124946 2416 7294 60999876 6177",
	"415927 1383 0335 749879 5391",
	"2128 21818966 2474 2676 1575",
	"0151 211628 2183 525935 8697",
	"1242 1329 20739986 9156 6596",
	"6181 51889775 7365 4584",

	"1118 118188 1888",                          // 口
	"2129 217179 2474 2979",                     // 日
	"2129 217179 2474 2676 2979",                // 目
	"1219 128289 1585 5159 1989",                // 田
	"1217 128287 1787 5059",                     // 中
	"1219 128289 2373 5157 3474 6677 2787 1989", // 国
	"2181 5158 0999",                            // 工
	"5058 5383 0999",                            // 上
	"0181 4149 6385",                            // 下
	"1181 5158 2585 0199 0999",
	"1282 4259 0999",          // 土
	"2282 5159 1999",          // 士
	"2181 0484 51463009 4599", // 天
	"4315 2181 3484 5658 0999",
	"50452809 4499",     // 人
	"315619 6199",       // 八
	"41452809 51838699", // 入
	"5159 2417 6487",    // 小
	"5114 4172 41632909 467799",
	"2484 515932 4577 0898",
	"017159 2172 5349 0484 0999",
	"12828756 51462508", // 力
	"11818968 51462508", // 刀
	"1121 3082 5373 3376 0696 4599",
	"218152 535937 0595", // 子
	"30152809 1393 2979 5158 3474",
	"1181 2024 7074 0595 3539 6569",
	"1292 5059 2464 3656 2797 4189",
	"2151 317742 5575 8271 0189",
	"5059 1353 3373 0595 322709 5589",
	"4062 1393 2385 7417 0999", // 立
	"3181 321608 3273 3464 5159 7898",
	"221608 22828967 2484 2787", // 月
	"1181 21717856 3474 0292",
	"2229 2272 2474 2676 277987 1282",
	"4132 2229 228289 2484 2787 2989", // 自
	"4052 1393 3474 2676 1879 188189",
	"5015 3383 2449 2585 0292 3489",
	"3181 2182 2484 535927 1989",
	"7113 1494 434927 0999", // 千-like
	"7103 1494 535937 1696", // 手-like
	"5014 3349 327254 1484 525936",
	"3052 1292 4087 664819 0999",
	"3052 1282 217154 3484 32898967",
	"4159 0343 1644 711649 658798",
	"2216 2252 1272 545937 0696 3429 6699",
	"5174 0282 517957 1189 832809 5476",
	"2033 7073 1393 5159 2585 0999",
	"1151 3189 7137 1474 645926 1989",
	"1182 314928 1262 0292 617948",
	"1131 1247 0343 2637 4189 9327",
	"7053 4282 1474 515927 0595",
	"1151 2119 2474 2676 8254 1989",
	"5183 4159 2584 2686 3949",
	"3161 1373 5259 2585 6238 7498",
	"4155 3272 3474 2686 37879875 0595",
	"2171 2524 2282 2474 3179 527959",
	"5059 036353 7446 577988",
	"1151 2191 0353 415937 7646 61799886",
}

var leftParts = []string{
	"3015 2319",             // 亻
	"0122 0425 0826",        // 氵
	"0242 212908 0534",      // 扌
	"0343 2129 2317 2446",   // 木
	"1021 03232946",         // 讠
	"0107 013137 0737",      // 口
	"0208 023238 0535 0838", // 日
	"1153 0121 2518 2636",
	"1105 2129 3244", // 忄
	"2144 02322406 2629 2547",
	"2131 0333 2128 0625 1737",
	"2015 0131 1119 1525 1837",
	"0118 01313826 0535 0737",
	"1022 03332708 2029 2535",
	"210311 311605 0836",
	"2343 2128 0745", // 土
}
var rightParts = []string{
	"5292 7098 5999",
	"5174 7193 706529 7699",
	"6181 6189 5484 5686 5989",
	"5091 819976 5484 5686",
	"609394 716908 5595",
	"5171 5484 7399 5999",
	"6292 7087 529979 6494 6696",
	"6191 6193 5393 757955 5595",
	"6169 619199 6494 6696 6999",
	"6191 769956 5292 6458 8698",
	"6054 6282 7486 4696 7589",
	"6282 728976 629179 5696",
	"5292 7179 5494 5595 5999",
	"5259 529299 5595 5999 7179",
	"8043 5393 757957 5696",
	"6091 5292 6393 6494 6268 6898",
	"7192 5494 6282 729976 6595",
	"6282 5474 62727647 8599 6999",
	"6191 6282 6393 7686 7889",
	"706229 5373 719997 8249",
}

// Single paths include curves, zigzags, arrows and mathematical symbols.
// A bend in these examples must never be learned as a required lift.
var unbrokenFamilies = []string{
	"017179", "11818977", "2271718868", "1171786857", "1181881811",
	"1831517369788828", "1415276111", "0162137998", "047485688496",
	"14848564748466", "0484648467", "1484688462", "8484244437",
	"11518391184309", "1151126979", "5161860919", "1105848899",
	"096189", "014881", "0109749719", "090112891899", "09018881",
	"11721888", "11821898", "081409377298", "0316297191", "0416299192",
	"811224453779", "821226481887", "216173441888", "1704296088",
	"0191880981", "6113042628497796836111", "713112133749786574",
	"5121131618396887846131", "240426365474868568463225",
	"1615357185", "712528714498", "21618466442998", "0145144995",
	"615119", "407129", "62366789", "815079", "6312", "2192", "416926",
}

func familyPaths(r *rand.Rand, code string, size, offset float64) [][]Vec2 {
	slope := .2*r.Float64() - .10
	skew := .2*r.Float64() - .13
	aspect := .78 + .45*r.Float64()
	var lines [][]Vec2
	for _, run := range strings.Fields(code) {
		var line []Vec2
		for i := 0; i < len(run); i += 2 {
			x, y := float64(run[i]-'0'), float64(run[i+1]-'0')
			d := Vec2{X: offset + (x*aspect+skew*y+.5*r.Float64())*size/9, Y: (y + slope*x + .5*r.Float64()) * size / 9}
			line = append(line, d)
		}
		lines = append(lines, line)
	}
	return lines
}

// Deliver all runs on a common sampling clock, including when a turn falls
// between reports. Absolute hand speed, return speed, scale and handwriting
// direction vary independently. There is no special timing signal for lifts.
func trainingPath(r *rand.Rand, lines [][]Vec2) (gesture, []liftLocation) {
	clock := time.Unix(10, 0)
	last := lines[0][0]
	quantum := []float64{.25, .5, 1, 1}[r.IntN(4)]
	dt := []float64{.002, .004, .008, .010, .016}[r.IntN(5)]
	round := func(v float64) float64 { return math.Round(v/quantum) * quantum }
	g := gesture{{X: round(last.X), Y: round(last.Y), T: clock}}
	var returns []liftLocation
	inkSpeed := 80 + r.Float64()*260
	liftSpeed := inkSpeed * (.58 + 2.2*r.Float64())
	if r.Float64() < .50 {
		liftSpeed = inkSpeed * (.8 + .45*r.Float64())
	}
	restChance := r.Float64() * .22
	now, next := 0., dt*r.Float64()
	add := func(p Vec2, at float64) {
		p = Vec2{X: round(p.X), Y: round(p.Y)}
		if p != g[len(g)-1].Vec2() {
			g = append(g, RawPoint{X: p.X, Y: p.Y, T: clock.Add(time.Duration(at * 1e9))})
		}
	}
	move := func(end Vec2, speed float64) {
		d := end.Sub(last)
		if r.Float64() < restChance {
			now += .03 + .1*r.Float64()
			add(last, math.Min(now, next))
			next = now + dt*r.Float64()
		}
		duration := d.Len() / (speed * (.68 + .68*r.Float64()))
		bow := d.Norm().PerpLeft().Scale((r.Float64()*2 - 1) * math.Min(.15*d.Len(), 5))
		ease := .15 + .82*r.Float64()
		for next < now+duration {
			t := (next - now) / duration
			t += ease * t * (1 - t) * (2*t - 1)
			q := last.Lerp(end, t).Add(bow.Scale(math.Sin(math.Pi * t)))
			q.X += .25 * (r.Float64() - .5)
			q.Y += .25 * (r.Float64() - .5)
			add(q, next)
			next += dt * (.82 + .36*r.Float64())
		}
		now += duration
		last = end
	}
	for i, s := range lines {
		if i > 0 {
			returns = append(returns, liftLocation{last, s[0]})
			move(s[0], liftSpeed)
		}
		for _, p := range s[1:] {
			move(p, inkSpeed)
		}
	}
	add(last, now)
	return g, returns
}

func TestMakeLiftTrainingSet(t *testing.T) {
	dest := os.Getenv("DEZIRO_LIFT_DATA")
	if dest == "" {
		t.Skip("Run tools/train_lifts.py to generate training data")
	}
	f, err := os.Create(dest)
	if err != nil {
		t.Fatal(err)
	}
	w := bufio.NewWriterSize(f, 1<<20)
	r := rand.New(rand.NewPCG(831, 812))
	var rows, positives int
	for range 60000 {
		code := penFamilies[r.IntN(len(penFamilies))]
		if r.Float64() < .52 {
			code = leftParts[r.IntN(len(leftParts))] + " " + rightParts[r.IntN(len(rightParts))]
		}
		negative := r.Float64() < .22
		if negative {
			code = unbrokenFamilies[r.IntN(len(unbrokenFamilies))]
		}
		size := 35 + r.Float64()*96
		lines := familyPaths(r, code, size, 0)
		if !negative && r.Float64() < .22 {
			lines = append(lines, familyPaths(r, penFamilies[r.IntN(len(penFamilies))], size, 1.15*size)...)
		}
		g, returns := trainingPath(r, lines)
		path := motionPath(g)
		if len(path) < 4 {
			continue
		}
		knots := gestureLandmarks(path, motionBreaks(path))
		for k := 1; k+2 < len(knots); k++ {
			a, b := path[knots[k]], path[knots[k+1]]
			span := a.pos.Dist(b.pos)
			if span < 6 {
				continue
			}
			var row [len(liftVector{}) + 1]float32
			x := liftFeatures(path, knots, k)
			copy(row[:], x[:])
			for _, e := range returns {
				if math.Max(a.pos.Dist(e.start), b.pos.Dist(e.end)) <= math.Min(4, .32*span) {
					row[len(x)] = 1
					positives++
					break
				}
			}
			if err := binary.Write(w, binary.LittleEndian, row); err != nil {
				t.Fatal(err)
			}
			rows++
		}
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("generated %d candidates, %d true returns", rows, positives)
}
