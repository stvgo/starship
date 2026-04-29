package main

import (
	"fmt"
	"image/color"
	"log"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	ScreenWidth  = 1024
	ScreenHeight = 576
	GroundY      = 520
)

// ------------------------------------------------------------
// Física y geometría básica
// ------------------------------------------------------------

type Vec2 struct{ X, Y float64 }

func (v Vec2) Add(o Vec2) Vec2 { return Vec2{v.X + o.X, v.Y + o.Y} }
func (v Vec2) Sub(o Vec2) Vec2 { return Vec2{v.X - o.X, v.Y - o.Y} }
func (v Vec2) Mul(s float64) Vec2  { return Vec2{v.X * s, v.Y * s} }
func (v Vec2) Len() float64         { return math.Hypot(v.X, v.Y) }

func rotate(x, y, angle float64) (float64, float64) {
	c, s := math.Cos(angle), math.Sin(angle)
	return x*c - y*s, x*s + y*c
}

func normalizeAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

// ------------------------------------------------------------
// Entidades
// ------------------------------------------------------------

type Body struct {
	Pos Vec2
	Vel Vec2
}

type Ship struct {
	Body
	Angle       float64 // 0 = punta arriba
	Fuel        float64
	MaxFuel     float64
	Alive       bool
	HasBoosters bool
	Width       float64
	Height      float64
}

func NewShip(x, y float64) Ship {
	return Ship{
		Body: Body{
			Pos: Vec2{X: x, Y: y},
			Vel: Vec2{X: 0, Y: 0},
		},
		Angle:       0,
		Fuel:        1000,
		MaxFuel:     1000,
		Alive:       true,
		HasBoosters: true,
		Width:       28,
		Height:      32,
	}
}

type Booster struct {
	Body
	Angle    float64
	Alive    bool
	Detached bool
}

type Asteroid struct {
	Body
	Radius float64
	Alive  bool
}

type Particle struct {
	Pos      Vec2
	Vel      Vec2
	Life     int
	MaxLife  int
	Size     float64
	Clr      color.Color
}

type Star struct {
	X, Y       float64
	Size       float64
	Parallax   float64
}

type Platform struct {
	X, Y, W, H float64
}

// ------------------------------------------------------------
// Game
// ------------------------------------------------------------

type GameState int

const (
	StateMenu GameState = iota
	StatePlaying
	StateGameOver
	StateVictory
)

type Game struct {
	state           GameState
	ship            Ship
	boosters        []*Booster
	asteroids       []*Asteroid
	particles       []*Particle
	stars           []*Star
	platform        Platform
	camera          Vec2
	phase           string
	separationDone  bool
	message         string
	messageTimer    int
	spawnTimer      int
	statsFuel       float64
	statsVelX       float64
	statsVelY       float64
}

func NewGame() *Game {
	rand.Seed(time.Now().UnixNano())

	g := &Game{
		state: StateMenu,
		ship:  NewShip(ScreenWidth/2, GroundY-40),
		platform: Platform{
			X: ScreenWidth/2 - 80,
			Y: GroundY,
			W: 160,
			H: 8,
		},
		stars: generateStars(300),
	}
	return g
}

func generateStars(n int) []*Star {
	stars := make([]*Star, n)
	for i := 0; i < n; i++ {
		stars[i] = &Star{
			X:        rand.Float64() * ScreenWidth,
			Y:        -rand.Float64() * 4000,
			Size:     1 + rand.Float64()*2,
			Parallax: 0.1 + rand.Float64()*0.4,
		}
	}
	return stars
}

// ------------------------------------------------------------
// Update
// ------------------------------------------------------------

func (g *Game) Update() error {
	switch g.state {
	case StateMenu:
		if ebiten.IsKeyPressed(ebiten.KeySpace) {
			g.startGame()
		}
	case StatePlaying:
		g.updatePlaying()
	case StateGameOver, StateVictory:
		if ebiten.IsKeyPressed(ebiten.KeyR) {
			g.resetGame()
		}
		if ebiten.IsKeyPressed(ebiten.KeySpace) {
			g.state = StateMenu
		}
	}
	return nil
}

func (g *Game) startGame() {
	*g = *NewGame()
	g.state = StatePlaying
	g.phase = "launch"
	g.message = "LAUNCH"
	g.messageTimer = 120
}

func (g *Game) resetGame() {
	g.startGame()
}

func (g *Game) updatePlaying() {
	s := &g.ship
	if !s.Alive {
		return
	}

	// ---------- Controles ----------
	left := ebiten.IsKeyPressed(ebiten.KeyArrowLeft)
	right := ebiten.IsKeyPressed(ebiten.KeyArrowRight)
	up := ebiten.IsKeyPressed(ebiten.KeyArrowUp)

	const rotSpeed = 0.06
	const thrustPower = 0.22
	const fuelConsumption = 0.6

	if left {
		s.Angle -= rotSpeed
	}
	if right {
		s.Angle += rotSpeed
	}
	s.Angle = normalizeAngle(s.Angle)

	// ---------- Física ----------
	gravity := 0.12
	drag := 0.0

	// Determinar fase por altitud
	altitude := GroundY - s.Pos.Y // mayor = más alto
	g.updatePhase(altitude)

	switch g.phase {
	case "launch", "reentry", "landing":
		gravity = 0.12
		drag = 0.0
	case "space", "return":
		gravity = 0.015
	}

	ax, ay := 0.0, 0.0
	if up && s.Fuel > 0 {
		ax = -math.Sin(s.Angle) * thrustPower
		ay = -math.Cos(s.Angle) * thrustPower
		s.Fuel -= fuelConsumption
		if s.Fuel < 0 {
			s.Fuel = 0
		}
		g.spawnThrustParticles(3)
	}

	// Partículas de reentrada atmosférica
	if g.phase == "reentry" && s.Vel.Y > 1.5 {
		for i := 0; i < 2; i++ {
			rx := s.Pos.X + (rand.Float64()-0.5)*20
			ry := s.Pos.Y + (rand.Float64()-0.5)*20
			p := &Particle{
				Pos:     Vec2{X: rx, Y: ry},
				Vel:     Vec2{X: (rand.Float64() - 0.5) * 0.5, Y: rand.Float64() * 0.5},
				Life:    15 + rand.Intn(15),
				MaxLife: 30,
				Size:    3 + rand.Float64()*4,
				Clr:     color.RGBA{255, 50 + uint8(rand.Intn(100)), 0, 200},
			}
			g.particles = append(g.particles, p)
		}
	}

	// Drag atmosférico en reentry
	if g.phase == "reentry" && s.Vel.Y > 0 {
		drag = 0.008
	}

	ay += gravity

	s.Vel.X += ax
	s.Vel.Y += ay
	s.Vel.X *= (1 - drag)
	s.Vel.Y *= (1 - drag)

	s.Pos.X += s.Vel.X
	s.Pos.Y += s.Vel.Y

	// Límites horizontales (wrap o bounce)
	if s.Pos.X < 20 {
		s.Pos.X = 20
		s.Vel.X *= -0.5
	}
	if s.Pos.X > ScreenWidth-20 {
		s.Pos.X = ScreenWidth - 20
		s.Vel.X *= -0.5
	}

	// ---------- Separación de etapas ----------
	if g.phase == "separation" && !g.separationDone {
		g.doSeparation()
	}

	// ---------- Boosters caída ----------
	for _, b := range g.boosters {
		if !b.Alive || !b.Detached {
			continue
		}
		b.Vel.Y += 0.12
		b.Pos.X += b.Vel.X
		b.Pos.Y += b.Vel.Y
		if b.Pos.Y >= GroundY {
			b.Alive = false
		}
	}
	// Limpiar boosters muertos
	if len(g.boosters) > 20 {
		alive := make([]*Booster, 0, len(g.boosters))
		for _, b := range g.boosters {
			if b.Alive {
				alive = append(alive, b)
			}
		}
		g.boosters = alive
	}

	// ---------- Asteroides ----------
	if g.phase == "space" || g.phase == "return" {
		g.spawnTimer++
		if g.spawnTimer > 90 {
			g.spawnTimer = 0
			g.spawnAsteroid()
		}
	}
	for _, a := range g.asteroids {
		if !a.Alive {
			continue
		}
		a.Pos.X += a.Vel.X
		a.Pos.Y += a.Vel.Y
		// Eliminar si sale mucho de pantalla
		if a.Pos.X < -100 || a.Pos.X > ScreenWidth+100 || a.Pos.Y < g.camera.Y-200 || a.Pos.Y > g.camera.Y+ScreenHeight+200 {
			a.Alive = false
		}
		// Colisión con nave
		dx := a.Pos.X - s.Pos.X
		dy := a.Pos.Y - s.Pos.Y
		if math.Hypot(dx, dy) < a.Radius+8 {
			g.gameOver("Destroyed by asteroid")
			return
		}
	}
	// Limpiar asteroides muertos periódicamente
	if len(g.asteroids) > 60 {
		alive := make([]*Asteroid, 0, len(g.asteroids))
		for _, a := range g.asteroids {
			if a.Alive {
				alive = append(alive, a)
			}
		}
		g.asteroids = alive
	}

	// ---------- Partículas ----------
	for i := len(g.particles) - 1; i >= 0; i-- {
		p := g.particles[i]
		p.Pos.X += p.Vel.X
		p.Pos.Y += p.Vel.Y
		p.Life--
		if p.Life <= 0 {
			g.particles = append(g.particles[:i], g.particles[i+1:]...)
		}
	}

	// ---------- Mensajes ----------
	if g.messageTimer > 0 {
		g.messageTimer--
		if g.messageTimer <= 0 {
			g.message = ""
		}
	}

	// ---------- Aterrizaje / Suelo ----------
	halfH := s.Height / 2
	if s.Pos.Y+halfH >= GroundY {
		// ¿Está sobre la plataforma?
		halfW := s.Width / 2
		onPlatform := s.Pos.X+halfW >= g.platform.X && s.Pos.X-halfW <= g.platform.X+g.platform.W

		if onPlatform {
			// Validar aterrizaje
			vy := math.Abs(s.Vel.Y)
			vx := math.Abs(s.Vel.X)
			ang := math.Abs(normalizeAngle(s.Angle)) // cerca de 0 es correcto (punta arriba, base abajo)

			g.statsFuel = s.Fuel
			g.statsVelX = vx
			g.statsVelY = vy

			if vy < 2.5 && vx < 1.8 && ang < 0.35 {
				g.victory()
				return
			}
			g.gameOver(fmt.Sprintf("Crash! VY:%.1f VX:%.1f ANG:%.1f", vy, vx, ang*180/math.Pi))
			return
		}
		// Suelo fuera de plataforma
		g.gameOver("Crashed into ground")
	}

	// ---------- Cámara ----------
	g.camera.Y = s.Pos.Y - ScreenHeight*0.6
	// clamp para no mostrar mucho bajo el suelo
	maxCam := GroundY - ScreenHeight + 40
	if g.camera.Y > maxCam {
		g.camera.Y = maxCam
	}
	if g.camera.Y < -3000 {
		g.camera.Y = -3000
	}
}

func (g *Game) updatePhase(altitude float64) {
	prev := g.phase
	s := &g.ship

	if altitude < 120 {
		if !g.separationDone {
			g.phase = "launch"
		} else if s.Vel.Y >= 0 {
			g.phase = "landing"
		} else {
			g.phase = "launch"
		}
	} else if altitude < 350 {
		if !g.separationDone && s.Vel.Y < 0 {
			g.phase = "separation"
		} else {
			g.phase = "space"
		}
	} else if altitude < 900 {
		g.phase = "space"
	} else {
		if s.Vel.Y > 0.3 {
			g.phase = "return"
		} else {
			g.phase = "space"
		}
	}

	// Overrides según regreso
	if altitude < 400 && s.Vel.Y > 0 && g.separationDone {
		g.phase = "reentry"
	}
	if altitude < 120 && s.Vel.Y >= 0 && g.separationDone {
		g.phase = "landing"
	}

	if g.phase != prev {
		g.message = strings.ToUpper(g.phase)
		g.messageTimer = 90
	}
}

func (g *Game) doSeparation() {
	g.separationDone = true
	s := &g.ship
	s.HasBoosters = false
	g.phase = "space"

	// Crear dos boosters que se desprenden
	for _, offset := range []float64{-14, 14} {
		bx, by := rotate(offset, 8, s.Angle)
		b := &Booster{
			Body: Body{
				Pos: Vec2{X: s.Pos.X + bx, Y: s.Pos.Y + by},
				Vel: Vec2{
					X: s.Vel.X + rand.Float64()*2 - 1,
					Y: s.Vel.Y + 1 + rand.Float64(),
				},
			},
			Angle:    s.Angle,
			Alive:    true,
			Detached: true,
		}
		g.boosters = append(g.boosters, b)
	}
	g.message = "STAGE SEP"
	g.messageTimer = 120
}

func (g *Game) spawnAsteroid() {
	// Aparece a los lados y cruza la pantalla
	// Evitar spawnear directamente encima de la nave
	var y float64
	for attempts := 0; attempts < 10; attempts++ {
		y = g.camera.Y + rand.Float64()*ScreenHeight
		if math.Abs(y-g.ship.Pos.Y) > 80 {
			break
		}
	}
	var x, vx float64
	if rand.Intn(2) == 0 {
		x = -50
		vx = 1 + rand.Float64()*2
	} else {
		x = ScreenWidth + 50
		vx = -1 - rand.Float64()*2
	}
	a := &Asteroid{
		Body: Body{
			Pos: Vec2{X: x, Y: y},
			Vel: Vec2{X: vx, Y: (rand.Float64() - 0.5) * 0.5},
		},
		Radius: 10 + rand.Float64()*20,
		Alive:  true,
	}
	g.asteroids = append(g.asteroids, a)
}

func (g *Game) spawnThrustParticles(count int) {
	s := &g.ship
	for i := 0; i < count; i++ {
		// Base de la nave (8 píxeles abajo del centro local)
		baseX, baseY := rotate(0, 12, s.Angle)
		px := s.Pos.X + baseX
		py := s.Pos.Y + baseY
		// Velocidad opuesta a la dirección del empuje + spread
		spread := (rand.Float64() - 0.5) * 0.5
		vx := math.Sin(s.Angle)*1.5 + spread + (rand.Float64()-0.5)*0.5
		vy := math.Cos(s.Angle)*1.5 + spread + (rand.Float64()-0.5)*0.5
		p := &Particle{
			Pos:     Vec2{X: px, Y: py},
			Vel:     Vec2{X: vx, Y: vy},
			Life:    20 + rand.Intn(20),
			MaxLife: 40,
			Size:    2 + rand.Float64()*3,
			Clr:     color.RGBA{255, 100 + uint8(rand.Intn(100)), 0, 200},
		}
		g.particles = append(g.particles, p)
	}
}

func (g *Game) gameOver(reason string) {
	g.ship.Alive = false
	g.state = StateGameOver
	g.message = reason
	// Explosión
	for i := 0; i < 40; i++ {
		angle := rand.Float64() * 2 * math.Pi
		speed := 1 + rand.Float64()*4
		p := &Particle{
			Pos:     Vec2{X: g.ship.Pos.X, Y: g.ship.Pos.Y},
			Vel:     Vec2{X: math.Cos(angle) * speed, Y: math.Sin(angle) * speed},
			Life:    30 + rand.Intn(30),
			MaxLife: 60,
			Size:    3 + rand.Float64()*5,
			Clr:     color.RGBA{255, 50 + uint8(rand.Intn(100)), 0, 255},
		}
		g.particles = append(g.particles, p)
	}
}

func (g *Game) victory() {
	g.ship.Alive = false
	g.state = StateVictory
	g.message = "SUCCESSFUL LANDING"
}

// ------------------------------------------------------------
// Draw
// ------------------------------------------------------------

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{5, 5, 15, 255})

	// Estrellas (parallax)
	for i, s := range g.stars {
		sx := float32(s.X)
		sy := float32(math.Mod(s.Y-g.camera.Y*s.Parallax, float64(ScreenHeight)+10))
		for sy < -10 {
			sy += float32(ScreenHeight) + 10
		}
		for sy > ScreenHeight+10 {
			sy -= float32(ScreenHeight) + 10
		}
		alpha := uint8(100 + (i*37)%155)
		vector.DrawFilledCircle(screen, sx, sy, float32(s.Size), color.RGBA{255, 255, 255, alpha}, false)
	}

	// Suelo
	gy := float32(GroundY - g.camera.Y)
	vector.DrawFilledRect(screen, 0, gy, float32(ScreenWidth), float32(ScreenHeight), color.RGBA{40, 40, 45, 255}, false)

	// Plataforma
	px := float32(g.platform.X)
	py := float32(g.platform.Y - g.camera.Y)
	vector.DrawFilledRect(screen, px, py, float32(g.platform.W), float32(g.platform.H), color.RGBA{0, 180, 0, 255}, false)
	vector.DrawFilledRect(screen, px+5, py-4, float32(g.platform.W)-10, 4, color.RGBA{0, 220, 0, 255}, false)

	// Boosters
	for _, b := range g.boosters {
		if !b.Alive {
			continue
		}
		g.drawBooster(screen, b)
	}

	// Nave
	if g.ship.Alive {
		g.drawShip(screen)
	}

	// Asteroides
	for _, a := range g.asteroids {
		if !a.Alive {
			continue
		}
		ax := float32(a.Pos.X)
		ay := float32(a.Pos.Y - g.camera.Y)
		vector.DrawFilledCircle(screen, ax, ay, float32(a.Radius), color.RGBA{120, 120, 130, 255}, false)
		// Cráter simple
		vector.DrawFilledCircle(screen, ax+float32(a.Radius*0.3), ay-float32(a.Radius*0.2), float32(a.Radius*0.25), color.RGBA{90, 90, 100, 255}, false)
	}

	// Partículas
	for _, p := range g.particles {
		px := float32(p.Pos.X)
		py := float32(p.Pos.Y - g.camera.Y)
		alpha := float64(p.Life) / float64(p.MaxLife)
		size := float32(p.Size * alpha)
		if size < 0.5 {
			continue
		}
		vector.DrawFilledCircle(screen, px, py, size, p.Clr, false)
	}

	// HUD
	g.drawHUD(screen)

	// Mensajes flotantes (fase / eventos)
	if g.messageTimer > 0 && g.state == StatePlaying {
		drawCenteredText(screen, g.message, ScreenWidth/2, ScreenHeight/2-50)
	}
}

func (g *Game) drawShip(screen *ebiten.Image) {
	s := &g.ship
	sx := s.Pos.X
	sy := s.Pos.Y - g.camera.Y

	// Triángulo principal
	v1x, v1y := rotate(0, -14, s.Angle)
	v2x, v2y := rotate(-9, 10, s.Angle)
	v3x, v3y := rotate(9, 10, s.Angle)

	drawFilledTriangle(screen, sx+v1x, sy+v1y, sx+v2x, sy+v2y, sx+v3x, sy+v3y, color.RGBA{220, 220, 230, 255})
	// Borde
	drawLine(screen, sx+v1x, sy+v1y, sx+v2x, sy+v2y, color.RGBA{180, 180, 200, 255}, 1.5)
	drawLine(screen, sx+v2x, sy+v2y, sx+v3x, sy+v3y, color.RGBA{180, 180, 200, 255}, 1.5)
	drawLine(screen, sx+v3x, sy+v3y, sx+v1x, sy+v1y, color.RGBA{180, 180, 200, 255}, 1.5)

	// Ventana
	wx, wy := rotate(0, -6, s.Angle)
	vector.DrawFilledCircle(screen, float32(sx+wx), float32(sy+wy), 3, color.RGBA{50, 150, 255, 255}, false)

	if s.HasBoosters {
		// Dibujar boosters
		g.drawBoosterAttached(screen, sx, sy, s.Angle, -13)
		g.drawBoosterAttached(screen, sx, sy, s.Angle, 13)
	}
}

func (g *Game) drawBoosterAttached(screen *ebiten.Image, cx, cy, angle, offsetX float64) {
	// Rectángulo del booster
	verts := []struct{ x, y float64 }{
		{offsetX - 4, -2},
		{offsetX + 4, -2},
		{offsetX + 4, 14},
		{offsetX - 4, 14},
	}
	var path vector.Path
	rx, ry := rotate(verts[0].x, verts[0].y, angle)
	path.MoveTo(float32(cx+rx), float32(cy+ry))
	for i := 1; i < len(verts); i++ {
		rx, ry = rotate(verts[i].x, verts[i].y, angle)
		path.LineTo(float32(cx+rx), float32(cy+ry))
	}
	path.Close()
	vector.DrawFilledPath(screen, &path, color.RGBA{200, 200, 210, 255}, false, nil)
	// Borde
	for i := 0; i < len(verts); i++ {
		x1, y1 := rotate(verts[i].x, verts[i].y, angle)
		x2, y2 := rotate(verts[(i+1)%len(verts)].x, verts[(i+1)%len(verts)].y, angle)
		drawLine(screen, cx+x1, cy+y1, cx+x2, cy+y2, color.RGBA{150, 150, 160, 255}, 1)
	}
}

func (g *Game) drawBooster(screen *ebiten.Image, b *Booster) {
	bx := b.Pos.X
	by := b.Pos.Y - g.camera.Y
	verts := []struct{ x, y float64 }{
		{-4, -2}, {4, -2}, {4, 14}, {-4, 14},
	}
	var path vector.Path
	rx, ry := rotate(verts[0].x, verts[0].y, b.Angle)
	path.MoveTo(float32(bx+rx), float32(by+ry))
	for i := 1; i < len(verts); i++ {
		rx, ry = rotate(verts[i].x, verts[i].y, b.Angle)
		path.LineTo(float32(bx+rx), float32(by+ry))
	}
	path.Close()
	vector.DrawFilledPath(screen, &path, color.RGBA{180, 180, 190, 255}, false, nil)
}

func (g *Game) drawHUD(screen *ebiten.Image) {
	// Combustible
	ebitenutil.DebugPrintAt(screen, "FUEL", 10, 10)
	barW := 120.0
	fuelRatio := g.ship.Fuel / g.ship.MaxFuel
	if fuelRatio < 0 {
		fuelRatio = 0
	}
	vector.DrawFilledRect(screen, 50, 10, float32(barW), 14, color.RGBA{60, 60, 60, 255}, false)
	fuelColor := color.RGBA{0, 220, 0, 255}
	if fuelRatio < 0.3 {
		fuelColor = color.RGBA{220, 200, 0, 255}
	}
	if fuelRatio < 0.1 {
		fuelColor = color.RGBA{220, 50, 0, 255}
	}
	vector.DrawFilledRect(screen, 50, 10, float32(barW*fuelRatio), 14, fuelColor, false)

	// Velocidad, altitud y ángulo
	vy := g.ship.Vel.Y
	vx := g.ship.Vel.X
	alt := GroundY - g.ship.Pos.Y
	angDeg := math.Abs(normalizeAngle(g.ship.Angle)) * 180 / math.Pi
	hud := fmt.Sprintf("VY:%5.1f VX:%5.1f ALT:%5.0f ANG:%4.0f", vy, vx, alt, angDeg)
	ebitenutil.DebugPrintAt(screen, hud, 10, 30)

	if g.ship.Fuel <= 0 && g.state == StatePlaying {
		drawCenteredText(screen, "FUEL EMPTY", ScreenWidth/2, ScreenHeight/2+80)
	}

	// Estado
	if g.state == StateMenu {
		drawCenteredText(screen, "STARSHIP LANDING", ScreenWidth/2, ScreenHeight/2-80)
		drawCenteredText(screen, "Arrow keys to rotate and thrust", ScreenWidth/2, ScreenHeight/2-20)
		drawCenteredText(screen, "Land softly on the green pad", ScreenWidth/2, ScreenHeight/2+10)
		drawCenteredText(screen, "Press SPACE to start", ScreenWidth/2, ScreenHeight/2+60)
	}

	if g.state == StateGameOver {
		drawCenteredText(screen, "GAME OVER", ScreenWidth/2, ScreenHeight/2-60)
		drawCenteredText(screen, g.message, ScreenWidth/2, ScreenHeight/2-10)
		drawCenteredText(screen, "Press R to retry", ScreenWidth/2, ScreenHeight/2+40)
	}

	if g.state == StateVictory {
		drawCenteredText(screen, "SUCCESS!", ScreenWidth/2, ScreenHeight/2-60)
		drawCenteredText(screen, fmt.Sprintf("Fuel left: %.0f", g.statsFuel), ScreenWidth/2, ScreenHeight/2-10)
		drawCenteredText(screen, fmt.Sprintf("Landing VY: %.2f  VX: %.2f", g.statsVelY, g.statsVelX), ScreenWidth/2, ScreenHeight/2+15)
		drawCenteredText(screen, "Press R to retry", ScreenWidth/2, ScreenHeight/2+60)
	}
}

// ------------------------------------------------------------
// Helpers de dibujo
// ------------------------------------------------------------

func drawFilledTriangle(screen *ebiten.Image, x1, y1, x2, y2, x3, y3 float64, c color.Color) {
	var path vector.Path
	path.MoveTo(float32(x1), float32(y1))
	path.LineTo(float32(x2), float32(y2))
	path.LineTo(float32(x3), float32(y3))
	path.Close()
	vector.DrawFilledPath(screen, &path, c, false, nil)
}

func drawLine(screen *ebiten.Image, x1, y1, x2, y2 float64, c color.Color, width float32) {
	vector.StrokeLine(screen, float32(x1), float32(y1), float32(x2), float32(y2), width, c, false)
}

func drawCenteredText(screen *ebiten.Image, text string, cx, cy int) {
	// ebitenutil.DebugPrint usa una fuente de ~6px por carácter
	w := len(text) * 7
	x := cx - w/2
	ebitenutil.DebugPrintAt(screen, text, x, cy)
}

// ------------------------------------------------------------
// Layout
// ------------------------------------------------------------

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return ScreenWidth, ScreenHeight
}

// ------------------------------------------------------------
// Main
// ------------------------------------------------------------

func main() {
	ebiten.SetWindowSize(ScreenWidth, ScreenHeight)
	ebiten.SetWindowTitle("Starship Landing")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeDisabled)
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
