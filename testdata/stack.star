# A vertical gap does not contribute to either horizontal width.
def intrinsic(r):
    label, description = r.items
    a = r.intrinsic(label)
    b = r.intrinsic(description)
    return compose.widths(max(a.min_content, b.min_content),
                          max(a.max_content, b.max_content))

def compose_box(r):
    label, description = r.items
    top = r.layout_at(label, r.width)
    bottom = r.layout_at(description, r.width)
    return compose.vbox(top, compose.vspace(r.params.gap), bottom)
