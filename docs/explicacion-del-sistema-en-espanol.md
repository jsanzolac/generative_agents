# Explicación del sistema en español

> Qué hace este código, por qué existe, cómo funciona realmente y por qué la propuesta de migración a Go importa.

---

## 1. Resumen ejecutivo

Si hubiera que explicar este sistema en una sola frase, sería esta:

**Es un motor de simulación social con agentes generativos que viven en un mundo compartido, recuerdan cosas, toman decisiones, conversan entre sí y se mueven paso a paso dentro de una interfaz visual.**

Visto desde negocio o producto, no es solo "un juego" ni solo "un wrapper del modelo". Es una plataforma experimental para simular comportamiento social persistente.

La idea central es que cada personaje:

1. percibe lo que pasa cerca
2. recupera recuerdos relevantes
3. decide qué hacer
4. a veces habla con otros agentes
5. actualiza su estado interno
6. se mueve dentro del entorno
7. sigue acumulando historia a lo largo del tiempo

Eso permite observar fenómenos como:

1. rutinas diarias emergentes
2. interacciones sociales persistentes
3. memoria de eventos previos
4. cambios de comportamiento según contexto
5. continuidad narrativa en una población de agentes

Desde una perspectiva técnica, el frontend solo muestra el mundo. El backend es el que realmente "piensa".

---

## 2. Qué problema intenta resolver este sistema

En muchos productos con IA, el modelo responde a un prompt aislado. Eso sirve para chat, generación de texto o automatización puntual, pero no sirve para simular una sociedad persistente.

Este repositorio intenta resolver otro problema:

**¿Cómo se construye un conjunto de personajes autónomos que mantengan identidad, memoria, rutina y relaciones dentro de un mismo mundo?**

Ese problema tiene varias dimensiones:

1. **Persistencia:** el personaje no puede empezar desde cero en cada interacción.
2. **Contexto espacial:** importa dónde está, con quién está cerca y qué hay a su alrededor.
3. **Planificación:** necesita una agenda o intención de corto y largo plazo.
4. **Memoria recuperable:** no basta con guardar datos; debe recordar lo relevante en el momento correcto.
5. **Interacción social:** un agente debe poder reaccionar a otro y sostener una conversación.
6. **Continuidad temporal:** el sistema debe evolucionar step a step, no solo responder una sola vez.

Por eso este código no es únicamente "integración con OpenAI". Es un sistema de orquestación de cognición, memoria, estado del mundo y sincronización visual.

---

## 3. Qué es exactamente lo que se ve en pantalla

Lo que el usuario ve en la interfaz es una representación simplificada de un proceso más complejo.

En pantalla hay:

1. un mapa tile-based
2. sprites o personajes que se mueven
3. estados visuales como emojis o descripciones
4. eventualmente burbujas o señales de conversación

Pero lo importante es esto:

**la pantalla no decide nada**

La pantalla:

1. renderiza el mapa
2. anima movimientos
3. reporta posiciones actuales al backend
4. espera el siguiente archivo de movimiento

El backend:

1. mantiene el estado verdadero de la simulación
2. decide qué hará cada agente
3. actualiza memoria y estado interno
4. genera la siguiente instrucción de movimiento

En otras palabras:

**el frontend muestra la historia; el backend la produce**

---

## 4. Cómo está dividido el sistema

Hay dos grandes piezas.

## 4.1 Frontend

El frontend está en `environment/frontend_server/`.

Su responsabilidad es operativa y visual:

1. mostrar el mundo
2. mover personajes
3. recibir instrucciones del backend
4. devolver posiciones actualizadas

No contiene la inteligencia principal de los agentes.

## 4.2 Backend

El backend está en `reverie/backend_server/`.

Su responsabilidad es cognitiva y de simulación:

1. mantener instancias de los personajes
2. mantener el mundo y sus eventos
3. correr el pipeline cognitivo de cada agente
4. sincronizar el estado con el frontend
5. persistir memoria y estado en disco

Si alguien preguntara "¿dónde vive la lógica del producto?", la respuesta es: **en el backend**.

---

## 5. Qué representa un agente en este sistema

Cada agente no es simplemente un nombre más una posición.

Cada agente es una entidad compuesta por tres capas de memoria y un pipeline cognitivo.

## 5.1 Identidad

El agente tiene:

1. nombre
2. contexto personal
3. rasgos o historial inicial
4. estado actual

Eso le da continuidad. No responde como una IA genérica; responde como "ese personaje".

## 5.2 Memoria espacial

Es la parte que sabe cómo está organizado el mundo.

Le permite responder preguntas como:

1. qué sectores existen
2. qué arenas o habitaciones hay
3. qué objetos hay en cada lugar
4. qué lugares son accesibles

No es memoria emocional ni narrativa; es memoria del mapa.

## 5.3 Memoria asociativa

Es la memoria de eventos, pensamientos y conversaciones.

Aquí se acumulan cosas como:

1. algo que el agente observó
2. una conversación pasada
3. una reflexión que produjo
4. una idea ligada a un evento

Esta memoria es crítica porque permite recuperación semántica.

El agente no solo "guarda logs"; intenta recuperar lo más relevante según:

1. recencia
2. relevancia
3. importancia

Esa combinación es lo que hace que parezca recordar de forma más humana.

## 5.4 Scratch memory

Es la memoria de trabajo o estado operativo actual.

Aquí viven cosas como:

1. la acción actual
2. la descripción de lo que está haciendo
3. el objeto con el que interactúa
4. con quién está conversando
5. hasta cuándo dura esa conversación
6. su horario o plan del día
7. su ruta actual

Si la memoria asociativa es la "historia" del agente, el scratch es su "estado de ejecución".

---

## 6. Qué hace el sistema en cada step

La simulación corre en pasos discretos.

Cada step representa una pequeña cantidad de tiempo simulado, por ejemplo unos segundos.

En cada step pasa algo conceptualmente parecido a esto:

1. el backend espera a que el frontend termine de animar el step anterior
2. el backend lee la posición actual de cada agente
3. el backend actualiza el mundo
4. el backend hace pensar a cada agente
5. el backend decide el siguiente movimiento de cada agente
6. el backend escribe un archivo JSON con esa decisión
7. el frontend anima ese nuevo step

Este loop se repite miles de veces.

Eso quiere decir que el sistema no está diseñado para una respuesta puntual, sino para **simulación continua**.

---

## 7. El pipeline cognitivo real

El corazón del sistema es el pipeline cognitivo.

En el código actual, la secuencia conceptual es:

1. `perceive`
2. `retrieve`
3. `plan`
4. `reflect`
5. `execute`

Eso aparece en la implementación principal del movimiento del agente.

Cada etapa cumple un rol distinto.

## 7.1 Perceive

Aquí el agente mira su entorno inmediato.

Eso incluye:

1. qué eventos hay en tiles cercanos
2. qué personas u objetos están alrededor
3. si está ocurriendo una conversación
4. qué cambió recientemente en su vecindad

La percepción es importante porque el agente no debería actuar como si tuviera omnisciencia total. Debe reaccionar a lo que "ve".

Desde negocio, esta capa hace que los agentes parezcan situados en un mundo, no flotando en el vacío.

## 7.2 Retrieve

Una vez percibe algo, el agente intenta recordar cosas relevantes.

No usa toda su memoria siempre. Eso sería:

1. caro
2. confuso
3. poco realista

En vez de eso, activa una recuperación basada en:

1. qué acaba de percibir
2. qué recuerdos son semánticamente parecidos
3. qué recuerdos son importantes
4. qué recuerdos son recientes

Desde producto, esta capa es la que convierte a un agente "stateless" en un agente "con historia".

## 7.3 Plan

Aquí el agente decide qué hacer.

Esto puede incluir:

1. continuar una rutina
2. cambiar de actividad
3. moverse a otro lugar
4. reaccionar a otro agente
5. iniciar una conversación
6. ajustar su agenda

Esta es la capa más sensible del sistema, porque mezcla:

1. estado propio
2. estado del mundo
3. lecturas del estado de otros agentes
4. llamadas al modelo

En la arquitectura actual, aquí también ocurren mutaciones muy importantes del estado interno.

## 7.4 Reflect

Después de actuar, el agente puede producir reflexión.

No siempre ocurre, pero cuando ocurre sirve para:

1. generar pensamientos nuevos
2. consolidar aprendizajes
3. derivar conclusiones de eventos o conversaciones

Desde el punto de vista del producto, esta capa es la que ayuda a que los personajes no parezcan puramente reactivos.

No solo hacen cosas; también reinterpretan lo vivido.

## 7.5 Execute

Finalmente, el agente traduce su decisión cognitiva en movimiento concreto sobre el mapa.

Eso implica:

1. elegir tile siguiente
2. definir emoji o pronunciatio
3. producir una descripción visible
4. actualizar o seguir la ruta hacia un destino

Esta capa es el puente entre cognición y representación visual.

---

## 8. Cómo se coordinan backend y frontend

La comunicación entre backend y frontend ocurre por archivos JSON.

Eso puede sonar rudimentario, pero tiene una ventaja: deja una frontera muy clara entre simulación y visualización.

## 8.1 Flujo de archivos

En términos simples:

1. el backend escribe `movement/{step}.json`
2. el frontend lo lee y anima
3. el frontend escribe `environment/{step}.json`
4. el backend lo lee para el siguiente step

También existe un mecanismo de sincronización con `curr_step.json`.

## 8.2 Qué contiene el archivo de movimiento

Ese archivo contiene, por agente:

1. posición a la que debe moverse
2. emoji o estado visual
3. descripción textual
4. chat, si existe

Y también incluye metadata global como el tiempo simulado actual.

Esto es importante porque muestra algo esencial del producto:

**la verdad del mundo no está en el browser; está en el backend**

El browser solo consume el resultado.

---

## 9. Por qué el sistema es costoso y lento hoy

Aquí está el principal cuello de botella.

Cada step puede disparar múltiples llamadas al modelo por agente.

Si hay 25 agentes y cada uno hace varias llamadas para:

1. planificar
2. recuperar contexto
3. decidir si hablar
4. generar diálogo
5. producir reflexión

entonces el tiempo total por step se vuelve la suma de latencias de todos.

El problema no es tanto CPU local.

El problema es:

**espera secuencial por I/O de red hacia el proveedor del modelo**

En términos de negocio:

1. el sistema escala mal con más agentes
2. una simulación larga tarda muchísimo
3. la iteración experimental se vuelve lenta
4. el costo operacional crece con una arquitectura que no aprovecha paralelismo

Esta es la razón real detrás de la propuesta de migración.

---

## 10. Qué intenta resolver la propuesta en Go

La propuesta no debería entenderse como "reescribir por reescribir".

La tesis correcta es esta:

**hay que separar claramente el momento en que los agentes piensan del momento en que el sistema acepta esos pensamientos como estado oficial**

Ese punto es el corazón del rediseño.

## 10.1 El problema de la arquitectura actual

Hoy el sistema secuencial permite que, durante `plan()`, un agente:

1. lea estado de otros agentes
2. mutile su propio `scratch`
3. en algunos casos afecte el estado de otro agente

Eso es viable porque todo corre en un solo loop.

Pero en paralelo eso se vuelve peligroso, porque aparecerían preguntas como:

1. ¿qué pasa si dos agentes escriben estado al mismo tiempo?
2. ¿cuál versión gana?
3. ¿qué pasa si un agente lee un estado a medio actualizar?
4. ¿qué pasa si una conversación sobreescribe una planificación ya hecha?

El cambio a Go no sirve si esas preguntas siguen abiertas.

## 10.2 La idea correcta: decisiones tentativas y commit final

La nueva arquitectura propone esto:

1. congelar el mundo al inicio del step
2. dejar que todos los agentes piensen en paralelo contra esa foto congelada
3. producir decisiones tentativas
4. resolver conflictos sociales, por ejemplo conversaciones
5. elegir una sola acción final por agente
6. recién ahí escribir el estado oficial

Ese patrón se parece más a un motor transaccional o a un sistema de commit que a una simple ejecución de scripts.

Desde negocio, esto importa porque:

1. vuelve el sistema más escalable
2. lo hace más predecible
3. reduce errores de estado compartido
4. permite crecer sin que la lógica se vuelva inmanejable

---

## 11. Qué significa "congelar el mundo"

Congelar el mundo no significa pausar la simulación para siempre. Significa tomar una foto coherente del estado compartido al inicio del step.

Esa foto debe incluir:

1. eventos del mapa
2. posiciones
3. parte del estado visible de cada agente
4. señales públicas que otros agentes usan para decidir

Eso es importante porque hoy la planificación de un agente puede leer:

1. dirección actual de otro agente
2. descripción de su acción
3. si está conversando
4. su cooldown social
5. parte de su ruta o duración de acción

Si eso no se congela, el sistema paralelo leería datos inestables.

Entonces, conceptualmente:

**cada agente piensa contra una instantánea coherente del mundo, no contra un mundo que cambia debajo de sus pies**

---

## 12. Qué significa "acción tentativa"

Una acción tentativa es una propuesta, no una decisión final.

Por ejemplo, un agente podría proponer:

1. ir a un café
2. trabajar en cierta tarea
3. acercarse a otro agente
4. iniciar una conversación

Pero esa propuesta todavía no cambia el estado oficial del sistema.

Eso importa porque varios agentes podrían producir decisiones incompatibles entre sí.

Ejemplos:

1. dos agentes quieren hablar con la misma persona
2. un agente planea irse, pero termina siendo arrastrado a una conversación
3. una conversación debe reemplazar una acción que el agente había planeado

La arquitectura nueva dice:

**primero producimos propuestas; después elegimos cuál se vuelve verdad**

---

## 13. Por qué las conversaciones son el punto más delicado

La conversación es el caso más complejo porque no es una decisión individual.

Una conversación:

1. involucra al menos dos agentes
2. modifica el estado de ambos
3. puede alterar agendas y acciones
4. genera memoria social
5. consume varias llamadas al modelo

En la implementación secuencial actual, si A inicia una conversación con B antes del turno de B, entonces B ya entra a su propio turno con el estado cambiado.

Eso crea una dependencia temporal fuerte.

En la propuesta nueva, todos los agentes planean primero y la conversación se resuelve después.

Eso cambia una semántica:

1. B ya no sabe en ese momento que A va a hablarle
2. B podría planificar algo que luego se descarte

Esto no es necesariamente malo. De hecho, desde diseño de sistemas es más limpio.

Pero sí es importante entenderlo como una decisión arquitectónica, no como un detalle de implementación.

---

## 14. Qué se preserva y qué cambia con la migración

La propuesta intenta preservar ciertas propiedades del sistema actual.

## 14.1 Qué se preserva

1. el frontend sigue consumiendo el mismo contrato
2. la memoria de chat sigue entrando por percepción en el siguiente step
3. la reflexión sigue ocurriendo después de que el estado comprometido ya existe
4. la simulación sigue siendo step-based
5. los agentes siguen teniendo memoria y agenda

## 14.2 Qué cambia

1. la planificación deja de mutar estado oficial en vivo
2. las conversaciones se resuelven después del pensamiento paralelo
3. todos los agentes ven el mismo snapshot, en vez de una mezcla dependiente del orden del loop
4. algunas decisiones tentativas pueden descartarse

Desde negocio, el cambio importante es:

**el sistema pasa de ser un loop secuencial con efectos colaterales implícitos a ser un motor de simulación con fases explícitas**

Eso lo hace más explicable, más escalable y más mantenible.

---

## 15. Cómo leer este sistema como producto

Este repositorio puede verse de varias formas, y conviene no confundirlas.

## 15.1 No es solamente un videojuego

Aunque tenga mapa y personajes, la pieza valiosa no es el rendering.

La pieza valiosa es el motor de comportamiento social persistente.

## 15.2 No es solamente un experimento académico

Aunque tiene fuerte sabor de research, también contiene decisiones reales de plataforma:

1. persistencia
2. orquestación
3. sincronización
4. estado distribuido entre frontend y backend
5. costos de inferencia

## 15.3 No es solamente un wrapper de prompts

Sí usa muchos prompts, pero esos prompts están insertados en una arquitectura más grande:

1. memoria
2. reglas de mundo
3. secuenciamiento temporal
4. coordinación entre agentes

El valor del sistema no es solo "qué prompt se usa", sino "cómo se transforma una serie de prompts en un mundo social persistente".

---

## 16. Qué hace valioso a este código

Lo valioso no es una función aislada, sino la integración de varias capas:

1. agentes con identidad
2. memoria con recuperación
3. planificación contextual
4. mundo compartido
5. sincronización visual
6. persistencia entre steps

Eso permite usarlo como base para:

1. experimentos de agentes sociales
2. prototipos de mundos persistentes
3. simulaciones narrativas
4. demos de AI-native environments
5. research sobre coordinación, memoria y conducta emergente

Si se ejecuta bien, este tipo de sistema tiene más potencial estratégico que un simple chatbot, porque modela **poblaciones**, no solo **interacciones individuales**.

---

## 17. Qué significa "estado oficial" en este sistema

Este punto es clave para entender la propuesta de arquitectura.

En cualquier step hay dos tipos de verdad:

1. lo que un agente cree o propone
2. lo que el sistema acepta como estado oficial

Mientras eso está mezclado, el sistema es más difícil de paralelizar.

Cuando se separa, aparece un diseño más robusto:

1. snapshot para lectura
2. propuestas tentativas
3. resolución
4. commit

Ese patrón no solo mejora performance. Mejora gobernanza técnica.

Permite responder preguntas como:

1. qué parte del sistema puede leer
2. qué parte puede escribir
3. cuándo algo se vuelve definitivo
4. qué orden debe respetarse

Para un perfil de negocio técnico, esta separación es la diferencia entre una demo interesante y una plataforma que puede evolucionar.

---

## 18. Ejemplo narrado de un step

Supongamos que Maria y Klaus están cerca.

En un step, el sistema podría hacer esto:

1. Maria percibe a Klaus cerca del café.
2. Maria recupera recuerdos recientes sobre Klaus.
3. Maria decide que sería buena idea hablar con él.
4. Klaus, por su lado, percibe otra cosa y planea seguir trabajando.
5. En la arquitectura actual secuencial, si Maria va primero y dispara la conversación, Klaus podría ver ese cambio en el mismo step.
6. En la arquitectura propuesta, ambos producen primero su intención.
7. Luego el sistema resuelve que sí habrá conversación.
8. La acción tentativa de Klaus se reemplaza por la acción final de conversar.
9. El estado oficial de ambos se actualiza.
10. Después viene reflexión, ejecución y escritura del movimiento.

Este ejemplo muestra por qué el sistema es más que pathfinding o generación de texto.

Lo que realmente hace es **coordinar decisiones individuales dentro de una realidad compartida**.

---

## 19. Qué riesgos hay si no se entiende bien la arquitectura

Si alguien piensa que esto es "solo portar Python a Go", probablemente subestima los riesgos.

Los riesgos reales no son de sintaxis. Son de semántica del sistema.

Ejemplos:

1. duplicar memoria de chat por escribirla en el momento incorrecto
2. romper la agenda del agente si la acción y el schedule quedan desalineados
3. introducir carreras de datos entre agentes
4. cambiar involuntariamente el significado de la reflexión
5. romper el contrato con el frontend

Por eso la arquitectura debe documentar con precisión:

1. qué se congela
2. qué se decide en paralelo
3. qué se resuelve en secuencial
4. cuándo se hace commit
5. cuándo se limpia estado
6. cuándo se refleja

---

## 20. Cómo debería explicarse este sistema a un stakeholder

Una forma clara de explicarlo sería así:

**Tenemos un motor de simulación de agentes autónomos.**

Cada agente:

1. tiene memoria
2. percibe su entorno
3. planea acciones
4. puede interactuar socialmente
5. conserva continuidad entre pasos

La arquitectura actual funciona, pero escala mal porque procesa agentes de manera secuencial y mezcla pensamiento con mutación de estado.

La migración propuesta busca:

1. preservar el comportamiento observable
2. paralelizar la parte costosa
3. formalizar el punto donde el sistema compromete el estado final
4. hacer que el motor sea más mantenible y más rápido

Eso no es solo una mejora de performance.

Es una maduración de la arquitectura.

---

## 21. Conclusión

Este código está construido para simular una sociedad pequeña de agentes generativos con memoria, rutina, percepción y relaciones sociales dentro de un mundo persistente.

Su valor no está en una sola llamada al modelo, sino en la combinación de:

1. estado continuo
2. memoria recuperable
3. planificación
4. interacción entre agentes
5. sincronización con un entorno visual

La propuesta de migración a Go tiene sentido cuando se entiende correctamente:

**no se trata solo de cambiar de lenguaje**

Se trata de convertir un backend secuencial con mutaciones implícitas en un motor de simulación con fases explícitas, snapshot coherente, decisiones tentativas y commit final controlado.

Si eso se ejecuta bien, el sistema gana en:

1. velocidad
2. claridad arquitectónica
3. capacidad de escalar
4. facilidad para experimentar
5. confiabilidad del estado interno

Dicho de otra manera:

**el objetivo no es solo que los agentes corran más rápido; es que el sistema sea una plataforma más seria para simular comportamiento social persistente.**
