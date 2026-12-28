#version 450

layout(std430, set = 2, binding = 0) readonly buffer PathData {
    vec4 data[];
};

layout(std140, set = 3, binding = 0) uniform PathUniform {
    vec4 premul;
    uint base;
    int clipY;
    uint evenOdd;
};

layout(location = 0) out vec4 color;

bool inside(int winding) {
    return evenOdd != 0u ? (winding & 1) != 0 : winding != 0;
}

int coveredColumns(ivec4 winding) {
    bvec4 filled = evenOdd != 0u ? notEqual(winding & 1, ivec4(0))
                                 : notEqual(winding, ivec4(0));
    ivec4 n = ivec4(filled);
    return n.x + n.y + n.z + n.w;
}

void main() {
    vec2 pixel = floor(gl_FragCoord.xy);
    uint band = uint(int(pixel.y) - clipY) / 8u;
    vec4 header = data[base + band];
    if (pixel.x < header.z || pixel.x >= header.w || header.y == 0.0) {
        discard;
    }

    uint first = base + uint(header.x);
    uint end = first + uint(header.y);
    vec4 left = pixel.x + vec4(1, 3, 5, 7) / 16.0;
    vec4 right = pixel.x + vec4(9, 11, 13, 15) / 16.0;
    int covered = 0;
    for (int j = 0; j < 8; ++j) {
        float y = pixel.y + (float(j) + 0.5) / 8.0;
        int rowWinding = 0;
        ivec4 wl = ivec4(0);
        ivec4 wr = ivec4(0);
        bool split = false;
        for (uint i = first; i < end; ++i) {
            vec4 edge = data[i];
            // Interpolate from the same endpoint in either direction so a
            // coincident edge traversed in reverse gives the same crossing.
            bool down = edge.y < edge.w;
            vec2 lo = down ? edge.xy : edge.zw;
            vec2 hi = down ? edge.zw : edge.xy;
            if (y < lo.y || y >= hi.y) {
                continue;
            }
            precise float x = lo.x + (hi.x - lo.x) * ((y - lo.y) / (hi.y - lo.y));
            int step = down ? 1 : -1;
            if (x > right.w) {
                rowWinding += step;
            } else if (x > left.x) {
                split = true;
                wl += step * ivec4(lessThan(left, vec4(x)));
                wr += step * ivec4(lessThan(right, vec4(x)));
            }
        }
        // If no crossing separated the columns, test the row just once.
        if (!split) {
            covered += inside(rowWinding) ? 8 : 0;
        } else {
            covered += coveredColumns(wl + rowWinding) + coveredColumns(wr + rowWinding);
        }
    }

    if (covered == 0) {
        discard;
    }
    color = premul * (float(covered) / 64.0);
}
