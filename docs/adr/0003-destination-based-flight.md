# Destination-based flight

Flight is destination-based rather than a continuously held stop/start movement mode. A click sends a `MoveTo` intent, the client predicts travel immediately, and the server simulates toward the latest accepted destination until it is reached or another rule interrupts it. While LMB is held, local prediction follows the cursor every frame while network intents are sent immediately and then at most about every 700 milliseconds when the destination changes meaningfully; releasing LMB sends no stop command, so the ship continues toward the last received destination.
