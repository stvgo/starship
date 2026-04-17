package main

import (
	_ "image/png"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

var img *ebiten.Image

// init se ejecuta una sola vez al arrancar el programa, antes de main.
// Úsala para cargar recursos: imágenes, sonidos, fuentes, etc.
// Si algo falla aquí el juego no arranca (log.Fatal).
func init() {
	var err error
	img, _, err = ebitenutil.NewImageFromFile("starship_1.png")
	if err != nil {
		log.Fatal(err)
	}
}

// Game es la estructura principal del juego.
// Agrega aquí los campos que necesites para guardar el estado:
//   - posición del jugador (x, y float64)
//   - velocidad, puntuación, vidas, nivel, etc.
//   - listas de enemigos, balas, etc.
type Game struct {
	X, Y float64
}

// Update se llama 60 veces por segundo (cada tick).
// Aquí va TODA la lógica del juego, nunca dibujes aquí:
//   - leer teclado/mouse: ebiten.IsKeyPressed(ebiten.KeyArrowLeft)
//   - mover al jugador, enemigos, balas
//   - detectar colisiones
//   - actualizar puntuación, vidas, nivel
//   - cambiar de pantalla (menú → juego → game over)
//
// Retorna error para salir del juego, nil para continuar.

func (g *Game) Update() error {
	w := ebiten.IsKeyPressed(ebiten.KeyArrowUp)
	a := ebiten.IsKeyPressed(ebiten.KeyArrowLeft)
	d := ebiten.IsKeyPressed(ebiten.KeyArrowRight)
	s := ebiten.IsKeyPressed(ebiten.KeyArrowDown)

	if w {
		g.Y = -2
	}

	if a {
		g.X = -2
	}

	if s {
		g.Y = 2
	}

	if d {
		g.X = 2
	}

	return nil
}

// Draw se llama cada frame para dibujar la pantalla.
// Aquí va TODO lo visual, nunca pongas lógica aquí:
//   - limpiar pantalla: screen.Fill(color.Black)
//   - dibujar fondo, jugador, enemigos, balas
//   - dibujar texto (score, vidas): ebitenutil.DebugPrint(screen, "Score: 0")
//   - usar ebiten.DrawImageOptions{} para posicionar/escalar/rotar imágenes
//
// El parámetro screen es el lienzo donde dibujas todo.
func (g *Game) Draw(screen *ebiten.Image) {

	op := &ebiten.DrawImageOptions{}

	op.GeoM.Translate(g.X, g.Y)
	screen.DrawImage(img, op)
}

// Layout define la resolución interna del juego (independiente del tamaño de ventana).
// outsideWidth/outsideHeight = tamaño real de la ventana del sistema operativo.
// Retorna el tamaño lógico que usa el juego internamente.
// Ebiten escala automáticamente si la ventana cambia de tamaño.
func (g *Game) Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int) {
	return 1024, 576
}

// main configura la ventana e inicia el game loop.
// El game loop llama Update → Draw → Update → Draw... a 60 fps hasta que el juego termina.
// Puedes cambiar aquí: tamaño de ventana, título, modo fullscreen, etc.
func main() {
	ebiten.SetWindowSize(1024, 576)
	ebiten.SetWindowTitle("Render an image")
	if err := ebiten.RunGame(&Game{}); err != nil {
		log.Fatal(err)
	}
}
