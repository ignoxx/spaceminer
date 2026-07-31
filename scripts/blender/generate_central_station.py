"""Generate the shader-ready central station base and normal-map renders.

Run with:
  blender --background --python scripts/blender/generate_central_station.py
"""

import math
from pathlib import Path

import bpy
from mathutils import Vector


ROOT = Path(__file__).resolve().parents[2]
OUTPUT = ROOT / "assets" / "images" / "stations"
OUTPUT.mkdir(parents=True, exist_ok=True)
MODEL_OUTPUT = ROOT / "assets" / "models" / "stations"
MODEL_OUTPUT.mkdir(parents=True, exist_ok=True)


def material(name, color, metallic=0.0, roughness=0.5, emission=None, strength=0.0):
    value = bpy.data.materials.new(name)
    value.diffuse_color = (*color, 1)
    value.use_nodes = True
    principled = value.node_tree.nodes.get("Principled BSDF")
    principled.inputs["Base Color"].default_value = (*color, 1)
    principled.inputs["Metallic"].default_value = metallic
    principled.inputs["Roughness"].default_value = roughness
    if emission:
        principled.inputs["Emission Color"].default_value = (*emission, 1)
        principled.inputs["Emission Strength"].default_value = strength
    return value


def bevel(obj, width=0.12, segments=3):
    modifier = obj.modifiers.new("machined bevel", "BEVEL")
    modifier.width = width
    modifier.segments = segments


def box(name, location, scale, mat, rotation=(0, 0, 0), bevel_width=0.1):
    bpy.ops.mesh.primitive_cube_add(location=location, rotation=rotation)
    obj = bpy.context.object
    obj.name = name
    obj.scale = scale
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    bevel(obj, bevel_width)
    obj.data.materials.append(mat)
    return obj


def cylinder(name, location, radius, depth, mat, vertices=48, rotation=(0, 0, 0)):
    bpy.ops.mesh.primitive_cylinder_add(vertices=vertices, radius=radius, depth=depth, location=location, rotation=rotation)
    obj = bpy.context.object
    obj.name = name
    bevel(obj, min(0.13, depth * 0.12), 3)
    obj.data.materials.append(mat)
    return obj


def cone(name, location, radius1, radius2, depth, mat, vertices=48):
    bpy.ops.mesh.primitive_cone_add(
        vertices=vertices,
        radius1=radius1,
        radius2=radius2,
        depth=depth,
        location=location,
    )
    obj = bpy.context.object
    obj.name = name
    bevel(obj, 0.09, 3)
    obj.data.materials.append(mat)
    return obj


def collar(name, location, major_radius, minor_radius, mat):
    bpy.ops.mesh.primitive_torus_add(
        major_radius=major_radius,
        minor_radius=minor_radius,
        major_segments=64,
        minor_segments=12,
        location=location,
    )
    obj = bpy.context.object
    obj.name = name
    obj.data.materials.append(mat)
    return obj


bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene
scene.render.engine = "BLENDER_EEVEE"
scene.render.resolution_x = 768
scene.render.resolution_y = 768
scene.render.resolution_percentage = 100
scene.render.image_settings.file_format = "PNG"
scene.render.image_settings.color_mode = "RGBA"
scene.render.film_transparent = True
scene.render.image_settings.color_depth = "8"
scene.view_settings.look = "AgX - Medium High Contrast"

hull = material("ceramic graphite", (0.055, 0.075, 0.09), metallic=0.82, roughness=0.3)
armor = material("armored slate", (0.12, 0.16, 0.19), metallic=0.72, roughness=0.42)
trim = material("dock bronze", (0.34, 0.14, 0.045), metallic=0.66, roughness=0.32)
cyan = material("navigation cyan", (0.01, 0.22, 0.27), metallic=0.2, roughness=0.28, emission=(0.01, 0.8, 1.0), strength=7)
amber = material("dock amber", (0.34, 0.09, 0.015), metallic=0.2, roughness=0.3, emission=(1.0, 0.22, 0.015), strength=5)

# A vertical deep-space city: a long armored spine with an inhabited crown,
# staggered docking terraces, and a tapered reactor keel. The deliberate
# asymmetry keeps it from reading as a wheel or generic orbital platform.
cylinder("central spine", (0, 0, 0.0), 0.68, 14.2, hull, vertices=48)
cone("reactor keel", (0, 0, -8.15), 0.12, 1.18, 2.7, armor, vertices=48)
cone("command crown", (0, 0, 7.55), 1.46, 0.48, 2.0, armor, vertices=48)
cylinder("crown lantern", (0, 0, 8.66), 0.28, 0.42, cyan, vertices=32)
cylinder("antenna mast", (0, 0, 9.62), 0.09, 1.55, trim, vertices=20)
cylinder("antenna beacon", (0, 0, 10.46), 0.16, 0.20, amber, vertices=20)

# Habitat and industrial decks widen and narrow down the tower.
deck_specs = (
    ("command habitat", 6.15, 1.18, 0.72, armor, 1.48, 0.10, cyan),
    ("upper habitation", 3.75, 1.48, 0.88, armor, 1.78, 0.12, cyan),
    ("cargo exchange", 0.85, 1.38, 1.02, trim, 1.72, 0.13, amber),
    ("foundry habitat", -2.25, 1.28, 0.88, armor, 1.62, 0.11, cyan),
    ("reactor shield", -5.45, 1.08, 0.92, hull, 1.42, 0.10, amber),
)
for name, z, radius, depth, deck_mat, ring_radius, ring_thickness, light_mat in deck_specs:
    cylinder(name, (0, 0, z), radius, depth, deck_mat, vertices=64)
    collar(f"{name} armor collar", (0, 0, z + depth * 0.10), ring_radius, ring_thickness, hull)
    collar(f"{name} light rail", (0, 0, z + depth * 0.56), ring_radius * 0.82, 0.055, light_mat)

# Staggered docking terraces create a stepped silhouette instead of four-way
# symmetry. Each dock has a lit approach trench and split capture jaws.
docks = (
    ("upper commercial dock", 4.05, math.radians(8), 4.30, 0.44),
    ("deep cargo dock", 0.72, math.radians(122), 5.05, 0.56),
    ("lower refinery dock", -3.85, math.radians(216), 3.65, 0.42),
)
for dock_index, (name, z, angle, length, width) in enumerate(docks):
    c, s = math.cos(angle), math.sin(angle)
    center_distance = 1.08 + length * 0.48
    box(
        name,
        (c * center_distance, s * center_distance, z),
        (length * 0.5, width, 0.30),
        armor,
        rotation=(0, 0, angle),
        bevel_width=0.15,
    )
    box(
        f"{name} upper truss",
        (c * center_distance, s * center_distance, z + 0.46),
        (length * 0.47, 0.13, 0.12),
        trim,
        rotation=(0, 0, angle),
        bevel_width=0.045,
    )
    tip = 1.08 + length
    for side in (-1, 1):
        box(
            f"{name} capture jaw {side}",
            (c * tip - s * side * 0.72, s * tip + c * side * 0.72, z),
            (0.84, 0.18, 0.62),
            hull,
            rotation=(0, 0, angle),
            bevel_width=0.10,
        )
    for light_index in range(7):
        distance = 1.75 + light_index * (length - 0.55) / 7
        box(
            f"{name} approach light {light_index}",
            (c * distance - s * width * 0.78, s * distance + c * width * 0.78, z + 0.34),
            (0.10, 0.07, 0.045),
            cyan if (light_index + dock_index) % 3 else amber,
            rotation=(0, 0, angle),
            bevel_width=0.02,
        )

# Long architectural ribs make the silhouette read as one inhabited tower,
# rather than a collection of floating rings.
for rib_index, angle in enumerate((0.32, 1.88, 3.42, 4.96)):
    c, s = math.cos(angle), math.sin(angle)
    box(
        f"continuous armor rib {rib_index}",
        (c * 0.92, s * 0.92, 0.15),
        (0.20, 0.34, 6.45),
        armor if rib_index % 2 == 0 else trim,
        rotation=(0, 0, angle),
        bevel_width=0.07,
    )
    for window_index in range(15):
        z = -5.9 + window_index * 0.84
        box(
            f"rib window {rib_index} {window_index}",
            (c * 1.28, s * 1.28, z),
            (0.065, 0.065, 0.13),
            cyan if (window_index + rib_index) % 4 else amber,
            rotation=(0, 0, angle),
            bevel_width=0.015,
        )

# Offset service towers and heavy equipment break the shaft into readable
# districts while preserving the long vertical mass.
for index, (angle, z, height) in enumerate(
    ((0.42, 5.1, 2.2), (2.28, 2.0, 2.8), (4.35, -1.25, 2.5), (0.95, -4.8, 2.1))
):
    c, s = math.cos(angle), math.sin(angle)
    box(
        f"service tower {index}",
        (c * 1.18, s * 1.18, z),
        (0.30, 0.42, height * 0.5),
        trim if index % 2 else armor,
        rotation=(0, 0, angle),
        bevel_width=0.08,
    )
    for light_index in range(3):
        box(
            f"service tower light {index} {light_index}",
            (c * 1.52, s * 1.52, z - height * 0.32 + light_index * height * 0.32),
            (0.08, 0.08, 0.12),
            cyan if index % 2 == 0 else amber,
            bevel_width=0.02,
        )

# Two asymmetric vertical annexes give the station real depth and a city-like
# profile without widening it into another orbital wheel.
box("habitation annex", (-1.72, 0.18, 2.8), (0.52, 0.70, 2.75), armor, rotation=(0, 0, -0.12), bevel_width=0.15)
box("habitation annex cap", (-1.72, 0.18, 5.72), (0.70, 0.84, 0.22), trim, rotation=(0, 0, -0.12), bevel_width=0.08)
box("industrial annex", (1.52, -0.38, -3.45), (0.60, 0.72, 2.20), hull, rotation=(0, 0, 0.18), bevel_width=0.15)
for annex_index in range(6):
    z = 0.65 + annex_index * 0.83
    box(f"habitation annex window {annex_index}", (-2.29, -0.06, z), (0.06, 0.16, 0.17), cyan, bevel_width=0.015)
for annex_index in range(5):
    z = -5.05 + annex_index * 0.78
    box(f"industrial annex furnace {annex_index}", (2.08, -0.64, z), (0.06, 0.16, 0.15), amber, bevel_width=0.015)

world = bpy.data.worlds.new("deep space")
scene.world = world
world.use_nodes = True
world.node_tree.nodes["Background"].inputs["Color"].default_value = (0.003, 0.006, 0.012, 1)
world.node_tree.nodes["Background"].inputs["Strength"].default_value = 0.08

bpy.ops.object.light_add(type="AREA", location=(3.5, -4.5, 8))
key = bpy.context.object
key.data.energy = 1150
key.data.shape = "DISK"
key.data.size = 7
key.data.color = (0.36, 0.8, 1.0)
bpy.ops.object.light_add(type="AREA", location=(-5, 2, 4))
fill = bpy.context.object
fill.data.energy = 700
fill.data.size = 6
fill.data.color = (1.0, 0.16, 0.035)

bpy.ops.object.camera_add(location=(14.8, -19.5, 6.4))
camera = bpy.context.object
scene.camera = camera
camera.data.type = "ORTHO"
camera.data.ortho_scale = 24.0
direction = Vector((0, 0, 0.2)) - camera.location
camera.rotation_euler = direction.to_track_quat("-Z", "Y").to_euler()

# Keep a real editable Blender model alongside the deterministic paired renders.
bpy.ops.wm.save_as_mainfile(filepath=str(MODEL_OUTPUT / "central.blend"))
scene.render.filepath = str(OUTPUT / "central.png")
bpy.ops.render.render(write_still=True)

# Render a camera-space tangent-style normal image as the paired shader input.
normal_material = bpy.data.materials.new("camera normal")
normal_material.use_nodes = True
nodes = normal_material.node_tree.nodes
links = normal_material.node_tree.links
nodes.clear()
output = nodes.new("ShaderNodeOutputMaterial")
emission = nodes.new("ShaderNodeEmission")
geometry = nodes.new("ShaderNodeNewGeometry")
transform = nodes.new("ShaderNodeVectorTransform")
transform.vector_type = "NORMAL"
transform.convert_from = "WORLD"
transform.convert_to = "CAMERA"
scale = nodes.new("ShaderNodeVectorMath")
scale.operation = "SCALE"
scale.inputs[3].default_value = 0.5
add = nodes.new("ShaderNodeVectorMath")
add.operation = "ADD"
add.inputs[1].default_value = (0.5, 0.5, 0.5)
links.new(geometry.outputs["Normal"], transform.inputs["Vector"])
links.new(transform.outputs["Vector"], scale.inputs[0])
links.new(scale.outputs["Vector"], add.inputs[0])
links.new(add.outputs["Vector"], emission.inputs["Color"])
links.new(emission.outputs["Emission"], output.inputs["Surface"])

for obj in scene.objects:
    if obj.type == "MESH":
        obj.data.materials.clear()
        obj.data.materials.append(normal_material)
for obj in scene.objects:
    if obj.type == "LIGHT":
        obj.hide_render = True
scene.view_settings.view_transform = "Standard"
scene.view_settings.look = "None"
scene.render.filepath = str(OUTPUT / "central_n.png")
bpy.ops.render.render(write_still=True)
