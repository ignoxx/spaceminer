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
cylinder("central spine", (0, 0, 0.0), 0.62, 10.8, hull, vertices=48)
cone("reactor keel", (0, 0, -6.15), 0.18, 1.12, 2.1, armor, vertices=48)
cone("command crown", (0, 0, 5.85), 1.72, 0.62, 1.9, armor, vertices=48)
cylinder("crown lantern", (0, 0, 6.92), 0.34, 0.32, cyan, vertices=32)
cylinder("antenna mast", (0, 0, 7.72), 0.10, 1.35, trim, vertices=20)
cylinder("antenna beacon", (0, 0, 8.43), 0.18, 0.18, amber, vertices=20)

# Habitat and industrial decks widen and narrow down the tower.
deck_specs = (
    ("command habitat", 4.35, 1.55, 0.62, armor, 1.92, 0.16, cyan),
    ("upper habitation", 2.75, 2.05, 0.74, armor, 2.48, 0.18, cyan),
    ("cargo exchange", 0.55, 1.74, 0.92, trim, 2.22, 0.20, amber),
    ("foundry habitat", -1.85, 1.58, 0.76, armor, 2.02, 0.17, cyan),
    ("reactor shield", -4.05, 1.24, 0.78, hull, 1.62, 0.16, amber),
)
for name, z, radius, depth, deck_mat, ring_radius, ring_thickness, light_mat in deck_specs:
    cylinder(name, (0, 0, z), radius, depth, deck_mat, vertices=64)
    collar(f"{name} armor collar", (0, 0, z + depth * 0.10), ring_radius, ring_thickness, hull)
    collar(f"{name} light rail", (0, 0, z + depth * 0.56), ring_radius * 0.82, 0.055, light_mat)

# Staggered docking terraces create a stepped silhouette instead of four-way
# symmetry. Each dock has a lit approach trench and split capture jaws.
docks = (
    ("north commercial dock", 2.85, 0.10, 4.55, 0.52),
    ("east cargo dock", 0.42, math.radians(116), 5.4, 0.68),
    ("lower refinery dock", -2.15, math.radians(205), 4.0, 0.48),
)
for dock_index, (name, z, angle, length, width) in enumerate(docks):
    c, s = math.cos(angle), math.sin(angle)
    center_distance = 1.35 + length * 0.48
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
    tip = 1.35 + length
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

# Vertical armor ribs and service pods add readable scale to the tall spine.
for index, (angle, z, height) in enumerate(
    ((0.42, 3.6, 1.9), (2.28, 1.5, 2.4), (4.35, -0.75, 2.1), (0.95, -3.2, 1.7))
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

bpy.ops.object.camera_add(location=(13.8, -17.5, 7.4))
camera = bpy.context.object
scene.camera = camera
camera.data.type = "ORTHO"
camera.data.ortho_scale = 20.5
direction = Vector((0, 0, 0.45)) - camera.location
camera.rotation_euler = direction.to_track_quat("-Z", "Y").to_euler()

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
